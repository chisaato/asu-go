'use strict';
'require view';
'require form';
'require uci';
'require fs';
'require ui';
'require dom';

return view.extend({
	handlePreview: function(statusEl, previewTextarea, ev) {
		dom.content(statusEl, null);
		previewTextarea.setValue(_('Running preview script…'));

		return Promise.all([
			fs.exec('/usr/libexec/sysupgrade-enhanced/preview.sh'),
			L.resolveDefault(uci.changes(), {})
		]).then(function(results) {
			const res = results[0] || {};
			const changes = results[1] || {};
			const hasUnsaved = Array.isArray(changes['sysupgrade-enhanced']) &&
				changes['sysupgrade-enhanced'].length > 0;

			const stdout = (res.stdout || '').trimEnd();
			const stderr = (res.stderr || '').trimEnd();
			let output = '';

			if (stdout && stderr)
				output = stdout + '\n\n--- stderr ---\n' + stderr;
			else if (stdout)
				output = stdout;
			else if (stderr)
				output = stderr;
			else
				output = _('(no output)');

			previewTextarea.setValue(output);

			const notices = [];

			if (res.code !== 0) {
				notices.push(E('div', { 'class': 'alert-message danger' },
					_('Preview script exited with code %d.').format(res.code)));
			}
			else {
				notices.push(E('div', { 'class': 'cbi-value-description' },
					_('Preview completed (exit code 0).')));
			}

			if (hasUnsaved) {
				notices.push(E('div', { 'class': 'alert-message warning' },
					_('Unsaved configuration changes detected. Save & Apply first for the preview to reflect your latest edits.')));
			}

			dom.content(statusEl, notices);
		}).catch(function(err) {
			const msg = (err && err.message) ? err.message : String(err);

			previewTextarea.setValue(msg);
			dom.content(statusEl, E('div', { 'class': 'alert-message danger' },
				_('Failed to run preview script: %s').format(msg)));
		});
	},

	render: function() {
		let m, s, o;

		m = new form.Map(
			'sysupgrade-enhanced',
			_('Sysupgrade Enhanced'),
			_('Configure backup filtering rules, external storage targets, and retention policies for sysupgrade.')
		);

		/* 启用 Map 级 Tab 布局（25.12 form.js：每个顶层 section 按 sectiontype 分组为 Tab，
		   Tab 标签取 section.title，故下面各 section 的 title 即 Tab 标题） */
		m.tabbed = true;

		/* Settings */
		s = m.section(
			form.NamedSection,
			'settings',
			'settings',
			_('常规'),
			_('Controls backup matching mode, retention limits, and size checks.')
		);

		o = s.option(
			form.ListValue,
			'mode',
			_('Backup mode'),
			_('Default mode backs up all sysupgrade files and applies exclude rules. Whitelist mode only backs up paths matched by include rules.')
		);
		o.value('default', _('Default (backup all, then exclude)'));
		o.value('whitelist', _('Whitelist only (backup matched include rules only)'));
		o.default = 'default';
		o.rmempty = false;

		o = s.option(
			form.Value,
			'keep',
			_('Keep backups'),
			_('Maximum number of backup archives to keep on target volumes (0 = unlimited).')
		);
		o.datatype = 'uinteger';
		o.default = '5';
		o.placeholder = '5';
		o.rmempty = false;

		o = s.option(
			form.Value,
			'keep_days',
			_('Retention days'),
			_('Remove backup archives older than this number of days (0 = disable age-based cleanup).')
		);
		o.datatype = 'uinteger';
		o.default = '0';
		o.placeholder = '0';
		o.rmempty = false;

		o = s.option(
			form.Value,
			'min_free_mb',
			_('Minimum free space (MB)'),
			_('Minimum free space in megabytes required on target volumes.')
		);
		o.datatype = 'uinteger';
		o.default = '64';
		o.placeholder = '64';
		o.rmempty = false;

		o = s.option(
			form.Value,
			'size_warn_mb',
			_('Size warning threshold (MB)'),
			_('Warn when the estimated backup size exceeds this threshold in megabytes (0 = disable).')
		);
		o.datatype = 'uinteger';
		o.default = '8';
		o.placeholder = '8';
		o.rmempty = false;

		/* Filter rules */
		s = m.section(
			form.GridSection,
			'rule',
			_('过滤规则'),
			_('Ordered filtering rules evaluated during backup generation. Drag rows to reorder.')
		);
		s.addremove = true;
		s.anonymous = true;
		s.sortable = true;
		s.nodescriptions = true;

		o = s.option(form.Flag, 'enabled', _('Enabled'));
		o.default = o.enabled;
		o.rmempty = false;
		o.editable = true;

		o = s.option(
			form.ListValue,
			'type',
			_('Rule type'),
			_('Choose whether this rule excludes paths, re-includes paths, or sets a maximum file size limit.')
		);
		o.value('exclude', _('Exclude'));
		o.value('include', _('Include'));
		o.value('max_size', _('Max file size'));
		o.default = 'exclude';
		o.rmempty = false;
		o.textvalue = function(section_id) {
			const val = this.cfgvalue(section_id);
			const labels = {
				exclude: _('Exclude'),
				include: _('Include'),
				max_size: _('Max file size')
			};
			return labels[val] || val || null;
		};

		o = s.option(
			form.DynamicList,
			'path',
			_('Paths'),
			_('Shell glob patterns to match files or directories (e.g. /etc/openclash/*.dat). Applies to Exclude and Include rules.')
		);
		o.placeholder = '/etc/example/*.dat';
		o.depends('type', 'exclude');
		o.depends('type', 'include');
		o.textvalue = function(section_id) {
			if (uci.get('sysupgrade-enhanced', section_id, 'type') === 'max_size')
				return '-';

			const items = L.toArray(this.cfgvalue(section_id));
			return items.length ? items.join(', ') : null;
		};

		o = s.option(
			form.Value,
			'size_mb',
			_('Max size (MB)'),
			_('Maximum single file size in megabytes; larger files are excluded unless matched by an Include rule. Applies to Max file size rules.')
		);
		o.datatype = 'uinteger';
		o.placeholder = '4';
		o.default = '4';
		o.rmempty = false;
		o.depends('type', 'max_size');
		o.textvalue = function(section_id) {
			if (uci.get('sysupgrade-enhanced', section_id, 'type') !== 'max_size')
				return '-';

			const val = this.cfgvalue(section_id);
			return (val != null && val !== '') ? '%s MB'.format(val) : null;
		};

		/* External targets */
		const targets = [
			{
				id: 'primary',
				title: _('主目标'),
				description: _('Primary external volume (matched by filesystem UUID) for storing sysupgrade backups. A fallback copy is always kept on /boot.')
			},
			{
				id: 'fallback',
				title: _('备用目标'),
				description: _('Secondary external volume used when the primary target is unavailable.')
			}
		];

		for (let i = 0; i < targets.length; i++) {
			const target = targets[i];

			s = m.section(
				form.NamedSection,
				target.id,
				'target',
				target.title,
				target.description
			);

			o = s.option(form.Flag, 'enabled', _('Enabled'));
			o.default = o.disabled;
			o.rmempty = false;

			o = s.option(
				form.Value,
				'uuid',
				_('Partition UUID'),
				_('Filesystem UUID of the target partition (e.g. from blkid).')
			);
			o.placeholder = 'xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx';
			o.rmempty = true;

			o = s.option(
				form.Value,
				'path',
				_('Backup directory'),
				_('Directory path inside the target volume where backup archives are stored.')
			);
			o.default = '/sysupgrade-backup';
			o.placeholder = '/sysupgrade-backup';
			o.rmempty = true;
		}

		/* Preview section rendered outside Map parsing so its state is never written to UCI */
		const statusEl = E('div', { 'style': 'margin-top:0.5em;' });
		const previewTextarea = new ui.Textarea('', {
			readonly: true,
			monospace: true,
			rows: 18,
			wrap: false,
			placeholder: _('Click "Preview backup list" to run the dry-run script and inspect included files, excluded items, and volume space.')
		});

		const previewSection = E('div', { 'class': 'cbi-section' }, [
			E('h3', {}, _('Backup Manifest Preview')),
			E('div', { 'class': 'cbi-section-descr' },
				_('Run a dry-run preview using the saved configuration to inspect what will be included or excluded.')),
			E('div', { 'class': 'cbi-section-node' }, [
				E('div', { 'class': 'cbi-value' }, [
					E('label', { 'class': 'cbi-value-title' }, _('Dry-run check')),
					E('div', { 'class': 'cbi-value-field' }, [
						E('button', {
							'type': 'button',
							'class': 'btn cbi-button cbi-button-action',
							'click': ui.createHandlerFn(this, 'handlePreview', statusEl, previewTextarea)
						}, [ _('Preview backup list') ]),
						statusEl
					])
				]),
				E('div', { 'class': 'cbi-value cbi-value-last' }, [
					E('label', { 'class': 'cbi-value-title' }, _('Preview output')),
					E('div', { 'class': 'cbi-value-field' }, [
						previewTextarea.render()
					])
				])
			])
		]);

		return m.render().then(function(mapNode) {
			/* Map 级 Tab 的 pane 即各 section 的根元素；把预览区块挂进 "常规"（settings）Tab 末尾，
			   使其随 Tab 一起显示。DOM 结构不符预期时退回 Map 底部（此时不在 Tab 内）。 */
			const tabbedEl = mapNode.querySelector('.cbi-map-tabbed');
			const generalPane = tabbedEl ? tabbedEl.querySelector('[data-tab="settings"]') : null;

			if (generalPane)
				generalPane.appendChild(previewSection);
			else
				mapNode.appendChild(previewSection);

			/* primary/fallback 两个 section 同为 target 类型，initTabGroup 会按 pane 各生成一个
			   Tab 项；switchTab 按 data-tab 名同时显示两个 pane，故保留首个 Tab 项并改名为
			   "备份目标"，删除多余的重复项，两个 section 即合并为一个 Tab。 */
			if (tabbedEl) {
				const targetLis = tabbedEl.parentNode
					.querySelectorAll('ul.cbi-tabmenu > li[data-tab="target"]');

				if (targetLis.length > 1) {
					const label = targetLis[0].querySelector('a');

					if (label)
						label.textContent = _('备份目标');

					for (let i = 1; i < targetLis.length; i++)
						targetLis[i].parentNode.removeChild(targetLis[i]);
				}
			}

			return mapNode;
		});
	}
});
