package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/chisaato/asu-go/internal/config"
	"github.com/chisaato/asu-go/internal/db"
	"github.com/chisaato/asu-go/internal/settings"
	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
)

// newConfigImportCommand 把 YAML、旧 overlay 与 job_timeout 合并后导入 SQLite。
// 优先级：settings.job_timeout > config.overlay > YAML 显式值。
func newConfigImportCommand(load func(*cobra.Command) (config.Config, error), path *string) *cobra.Command {
	var dryRun, force bool
	cmd := &cobra.Command{Use: "import", Short: "把 YAML 配置导入 SQLite 运行时设置", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			cfg, err := load(cmd)
			if err != nil {
				return err
			}
			configPath, err := config.FindConfigFile(*path)
			if err != nil {
				return err
			}
			raw, err := os.ReadFile(configPath)
			if err != nil {
				return fmt.Errorf("读取配置 %s: %w", configPath, err)
			}
			values, err := yamlImportValues(raw)
			if err != nil {
				return err
			}

			database, err := db.Open(ctx, cfg.DataDir)
			if err != nil {
				return err
			}
			defer func() { _ = database.Close() }()
			if err := database.Migrate(ctx); err != nil {
				return err
			}
			store := &settings.Store{DB: database.DB}
			if overlayRaw, ok, err := store.Config(ctx); err != nil {
				_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "警告: 读取 config.overlay 失败，忽略: %v\n", err)
			} else if ok {
				overlay, err := settings.DecodeOverlay(overlayRaw)
				if err != nil {
					_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "警告: 解析 config.overlay 失败，忽略: %v\n", err)
				} else {
					flattenValues("", overlay, values)
				}
			}
			if timeout, err := store.JobTimeout(ctx); err != nil {
				_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "警告: 读取 settings.job_timeout 失败，忽略: %v\n", err)
			} else if timeout > 0 {
				values["queue.job_timeout"] = timeout.String()
			}

			if !dryRun {
				if err := backupDatabase(ctx, database, cfg.DataDir, cmd.OutOrStdout()); err != nil {
					return err
				}
			}
			report, err := settings.Import(ctx, database.DB, values, settings.ImportOptions{Force: force, DryRun: dryRun})
			if err != nil {
				return err
			}
			printImportReport(cmd.OutOrStdout(), report, dryRun)
			return nil
		},
	}
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "只显示差异，不写库")
	cmd.Flags().BoolVar(&force, "force", false, "覆盖数据库中已有的键")
	return cmd
}

// newConfigExportCommand 打印 SQLite 中的运行时配置，secret 只显示是否已设置。
func newConfigExportCommand(load func(*cobra.Command) (config.Config, error)) *cobra.Command {
	return &cobra.Command{Use: "export", Short: "打印 SQLite 中的运行时配置（secret 掩码）", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := load(cmd)
			if err != nil {
				return err
			}
			database, err := db.OpenExisting(cmd.Context(), cfg.DataDir)
			if err != nil {
				return err
			}
			defer func() { _ = database.Close() }()
			values, err := settings.Export(cmd.Context(), database.DB)
			if err != nil {
				return err
			}
			tree := map[string]any{}
			for path, value := range values {
				setPath(tree, path, value)
			}
			encoder := yaml.NewEncoder(cmd.OutOrStdout())
			defer func() { _ = encoder.Close() }()
			return encoder.Encode(tree)
		},
	}
}

// yamlImportValues 只保留 YAML 中显式出现、且属于注册表的键。
// 静态字段仍由 YAML 管理；拼错的键由 config.Decode 的严格解码拒绝。
func yamlImportValues(raw []byte) (map[string]any, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("解析配置 YAML: %w", err)
	}
	explicit := map[string]bool{}
	if len(doc.Content) > 0 {
		collectExplicitPaths(doc.Content[0], nil, explicit)
	}
	cfg, err := config.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("解码配置: %w", err)
	}
	normalized, err := yaml.Marshal(cfg)
	if err != nil {
		return nil, fmt.Errorf("规范化配置: %w", err)
	}
	var tree map[string]any
	if err := yaml.Unmarshal(normalized, &tree); err != nil {
		return nil, fmt.Errorf("解析规范化配置: %w", err)
	}
	flat := map[string]any{}
	flattenValues("", tree, flat)

	registered := map[string]bool{}
	for _, def := range settings.Registry() {
		registered[def.Key] = true
	}
	values := map[string]any{}
	for path := range explicit {
		if !registered[path] {
			continue
		}
		if value, ok := flat[path]; ok {
			values[path] = value
		}
	}
	return values, nil
}

// collectExplicitPaths 展开锚点/别名，记录 YAML 中显式出现的叶子路径。
func collectExplicitPaths(node *yaml.Node, prefix []string, out map[string]bool) {
	node = resolveAlias(node)
	if node == nil || node.Kind != yaml.MappingNode {
		return
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		key := resolveAlias(node.Content[i])
		if key == nil || key.Kind != yaml.ScalarNode {
			continue
		}
		value := node.Content[i+1]
		if key.Value == "<<" {
			for _, merged := range mergeAliases(value) {
				collectExplicitPaths(merged, prefix, out)
			}
			continue
		}
		path := append(append([]string{}, prefix...), key.Value)
		if resolved := resolveAlias(value); resolved != nil && resolved.Kind == yaml.MappingNode {
			collectExplicitPaths(resolved, path, out)
			continue
		}
		out[strings.Join(path, ".")] = true
	}
}

func resolveAlias(node *yaml.Node) *yaml.Node {
	for node != nil && node.Kind == yaml.AliasNode {
		node = node.Alias
	}
	return node
}

// mergeAliases 返回 `<<` 合并键指向的映射，可能是单个别名或别名序列。
func mergeAliases(node *yaml.Node) []*yaml.Node {
	node = resolveAlias(node)
	if node == nil {
		return nil
	}
	if node.Kind != yaml.SequenceNode {
		return []*yaml.Node{node}
	}
	merged := make([]*yaml.Node, 0, len(node.Content))
	for _, item := range node.Content {
		merged = append(merged, resolveAlias(item))
	}
	return merged
}

// flattenValues 把嵌套 map 展开为点路径；列表与标量作为叶子。
func flattenValues(prefix string, value any, out map[string]any) {
	object, ok := value.(map[string]any)
	if !ok {
		if prefix != "" {
			out[prefix] = value
		}
		return
	}
	for key, item := range object {
		path := key
		if prefix != "" {
			path = prefix + "." + key
		}
		flattenValues(path, item, out)
	}
}

// setPath 把点路径还原为嵌套 map，供导出 YAML。
func setPath(tree map[string]any, path string, value any) {
	parts := strings.Split(path, ".")
	current := tree
	for _, part := range parts[:len(parts)-1] {
		next, ok := current[part].(map[string]any)
		if !ok {
			next = map[string]any{}
			current[part] = next
		}
		current = next
	}
	current[parts[len(parts)-1]] = value
}

// backupDatabase 用 VACUUM INTO 生成一致性快照，并打印回滚步骤。
func backupDatabase(ctx context.Context, database *db.DB, dataDir string, out io.Writer) error {
	dir := filepath.Join(dataDir, "backup")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("创建备份目录: %w", err)
	}
	stamp := time.Now().Format("20060102-150405")
	backup := filepath.Join(dir, "asu-"+stamp+".sqlite")
	for i := 1; ; i++ {
		if _, err := os.Stat(backup); errors.Is(err, os.ErrNotExist) {
			break
		}
		backup = filepath.Join(dir, fmt.Sprintf("asu-%s-%d.sqlite", stamp, i))
	}
	if _, err := database.ExecContext(ctx, `VACUUM INTO ?`, backup); err != nil {
		return fmt.Errorf("备份数据库: %w", err)
	}
	target := filepath.Join(dataDir, db.Filename)
	_, _ = fmt.Fprintf(out, "已备份数据库到 %s\n", backup)
	_, _ = fmt.Fprintf(out, "回滚: 停止服务后执行 cp %s %s 并删除 %s-wal、%s-shm\n", backup, target, target, target)
	return nil
}

func printImportReport(out io.Writer, report settings.ImportReport, dryRun bool) {
	if dryRun {
		_, _ = fmt.Fprintln(out, "（dry-run，不写库）")
	}
	actions := map[string]settings.ImportAction{}
	for _, action := range report.Actions {
		actions[action.Key] = action
	}
	registered := settings.RegistryByKey()
	for _, def := range settings.Registry() {
		action, ok := actions[def.Key]
		if !ok {
			_, _ = fmt.Fprintf(out, "默认   %s = %s\n", def.Key, formatDefault(def))
			continue
		}
		printAction(out, def, action)
	}
	for _, action := range report.Invalid {
		if _, ok := registered[action.Key]; !ok {
			_, _ = fmt.Fprintf(out, "非法   %s: %s\n", action.Key, action.Reason)
		}
	}
	_, _ = fmt.Fprintf(out, "汇总: 导入 %d，跳过 %d，非法 %d\n", len(report.Imported), len(report.Skipped), len(report.Invalid))
}

func printAction(out io.Writer, def settings.Definition, action settings.ImportAction) {
	switch action.Action {
	case "imported":
		_, _ = fmt.Fprintf(out, "导入   %s = %s -> %s\n", def.Key, formatDiffValue(action.Old), formatDiffValue(action.New))
	case "skipped":
		if action.Old != nil {
			_, _ = fmt.Fprintf(out, "跳过   %s = %v（%s）\n", def.Key, action.Old, action.Reason)
			return
		}
		_, _ = fmt.Fprintf(out, "跳过   %s（%s）\n", def.Key, action.Reason)
	case "invalid":
		_, _ = fmt.Fprintf(out, "非法   %s: %s\n", def.Key, action.Reason)
	}
}

func formatDefault(def settings.Definition) string {
	if def.Secret {
		if def.Default == nil || def.Default == "" {
			return "<未设置>"
		}
		return "<已设置>"
	}
	if def.Default == nil {
		return "null"
	}
	return fmt.Sprintf("%v", def.Default)
}

func formatDiffValue(value any) string {
	if value == nil {
		return "（无）"
	}
	return fmt.Sprintf("%v", value)
}
