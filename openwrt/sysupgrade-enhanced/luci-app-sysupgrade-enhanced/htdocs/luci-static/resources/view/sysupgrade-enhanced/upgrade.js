'use strict';
'require view';
'require rpc';
'require uci';
'require ui';
'require poll';
'require request';
'require fs';
'require dom';

/*
 * ASU 在线升级页：向 Attended Sysupgrade 服务请求定制固件镜像，
 * 构建完成后下载到设备 /tmp 并触发 sysupgrade 安装。
 */

return view.extend({
	/* imagebuilder_status → [百分比, 进度文案]，映射关系对齐 attendedsysupgrade */
	steps: {
		init: [0, _('已接收构建请求')],
		container_setup: [10, _('正在准备 ImageBuilder 容器')],
		validate_revision: [20, _('正在校验 revision')],
		validate_manifest: [30, _('正在校验软件包选择')],
		calculate_packages_hash: [40, _('正在计算软件包哈希')],
		download_imagebuilder: [20, _('正在下载 ImageBuilder 归档')],
		unpack_imagebuilder: [40, _('正在解包 ImageBuilder')],
		building_image: [50, _('正在生成固件镜像')],
		signing_images: [95, _('正在签名镜像')],
		done: [100, _('固件镜像构建完成')],
		failed: [100, _('固件镜像构建失败')]
	},

	/* 主代理后续补充的镜像抓取脚本（下载到 /tmp 并校验 sha256） */
	fetchScript: '/usr/libexec/sysupgrade-enhanced/fetch-image.sh',
	imagePath: '/tmp/sysupgrade-image.bin',
	defaultUrl: 'https://asu.misakacloud.dev',

	callPackagelist: rpc.declare({
		object: 'rpc-sys',
		method: 'packagelist'
	}),

	callSystemBoard: rpc.declare({
		object: 'system',
		method: 'board'
	}),

	callUpgradeStart: rpc.declare({
		object: 'rpc-sys',
		method: 'upgrade_start',
		params: ['keep']
	}),

	/* 构建请求哈希与轮询函数引用（poll.remove 需要同一引用） */
	requestHash: null,
	pollFn: null,

	/* 读取设备信息、已安装包列表与本插件 UCI 配置 */
	load: function() {
		return Promise.all([
			L.resolveDefault(this.callPackagelist(), {}),
			L.resolveDefault(this.callSystemBoard(), {}),
			L.resolveDefault(uci.load('sysupgrade-enhanced'), null)
		]).then(function(results) {
			const pkg = results[0] || {};
			const board = results[1] || {};

			return {
				packages: pkg.packages || {},
				board: board,
				asuUrl: uci.get_first('sysupgrade-enhanced', 'asu', 'url') || this.defaultUrl
			};
		}.bind(this));
	},

	/* 组装请求体；additional 为附加软件包数组 */
	buildRequest: function(data, version, rootfsSizeMb, filesystem, additional) {
		const release = data.board.release || {};
		const names = Object.keys(data.packages || {});

		for (let i = 0; i < additional.length; i++) {
			const name = (additional[i] || '').trim();

			if (name && names.indexOf(name) < 0)
				names.push(name);
		}

		const body = {
			client: 'luci-app-sysupgrade-enhanced',
			version: version,
			target: release.target,
			profile: data.board.board_name,
			packages: names.sort(),
			diff_packages: false,
			filesystem: filesystem || release.rootfs_type || null
		};

		/* 按协议要求移除空值字段（filesystem 缺失时同样不携带） */
		if (!body.filesystem)
			delete body.filesystem;

		const size = parseInt(rootfsSizeMb, 10);

		if (!isNaN(size) && size > 0)
			body.rootfs_size_mb = size;

		return body;
	},

	/* 错误详情统一转成可读文本 */
	formatDetail: function(detail) {
		if (detail == null || detail === '')
			return '';

		if (typeof(detail) == 'object')
			return JSON.stringify(detail, null, 2);

		return String(detail);
	},

	/* 展示错误模态：网络错误、非 2xx 响应、构建失败共用 */
	showError: function(title, detail, stdout, stderr) {
		const nodes = [
			E('p', {}, _('与 ASU 服务端通信失败或请求被拒绝，详细信息如下。')),
			E('pre', {
				'style': 'font-family:monospace;white-space:pre-wrap;max-height:320px;overflow:auto;'
			}, this.formatDetail(detail))
		];

		if (stdout)
			nodes.push(E('b', {}, 'STDOUT:'),
				E('pre', {
					'style': 'font-family:monospace;white-space:pre-wrap;max-height:220px;overflow:auto;'
				}, stdout));

		if (stderr)
			nodes.push(E('b', {}, 'STDERR:'),
				E('pre', {
					'style': 'font-family:monospace;white-space:pre-wrap;max-height:220px;overflow:auto;'
				}, stderr));

		nodes.push(E('div', { 'class': 'right' },
			E('div', { 'class': 'btn', 'click': ui.hideModal }, _('关闭'))));

		ui.showModal(title, nodes);
	},

	/* 从非 2xx 响应体提取 detail/stdout/stderr */
	parseErrorBody: function(response) {
		let json = {};

		try {
			json = response.json() || {};
		}
		catch (e) {
			json = {};
		}

		return {
			detail: json.detail !== undefined ? json.detail : ('HTTP %d'.format(response.status || 0)),
			stdout: json.stdout || '',
			stderr: json.stderr || ''
		};
	},

	/* 表单字段行（注意：dom.append 会把数组中的 null 渲染为字面量 "null"，须按条件拼接） */
	formRow: function(label, widget, description) {
		const fieldNodes = [widget.render()];

		if (description)
			fieldNodes.push(E('div', { 'class': 'cbi-value-description' }, description));

		return E('div', { 'class': 'cbi-value' }, [
			E('label', { 'class': 'cbi-value-title' }, label),
			E('div', { 'class': 'cbi-value-field' }, fieldNodes)
		]);
	},

	render: function(data) {
		const board = data.board || {};
		const release = board.release || {};
		const pkgCount = Object.keys(data.packages || {}).length;

		/* ASU 服务器地址 */
		this.urlWidget = new ui.Textfield(data.asuUrl || this.defaultUrl, {
			'placeholder': this.defaultUrl
		});

		/* 目标版本（默认当前版本） */
		this.versionWidget = new ui.Textfield(release.version || '', {
			'placeholder': release.version || ''
		});

		/* rootfs 大小（可选） */
		this.rootfsWidget = new ui.Textfield('', {
			'placeholder': _('留空则不携带该字段'),
			'datatype': 'uinteger'
		});

		/* 文件系统选择：保持当前 / squashfs / ext4 */
		const fsChoices = {
			'': _('保持当前'),
			'squashfs': 'squashfs',
			'ext4': 'ext4'
		};
		const currentFs = release.rootfs_type || '';

		if (currentFs && !fsChoices.hasOwnProperty(currentFs))
			fsChoices[currentFs] = currentFs;

		this.fsWidget = new ui.Dropdown(currentFs, fsChoices, {});

		/* 附加软件包 */
		this.pkgWidget = new ui.DynamicList([], null, {
			'placeholder': _('例如 luci-app-passwall')
		});

		/* 保留配置 */
		this.keepWidget = new ui.Checkbox('1', {});

		/* 设备信息表 */
		const infoTable = E('table', { 'class': 'table' }, [
			E('tr', { 'class': 'tr' }, [
				E('td', { 'class': 'td left', 'width': '33%' }, _('设备型号')),
				E('td', { 'class': 'td left' }, board.board_name || '-')
			]),
			E('tr', { 'class': 'tr' }, [
				E('td', { 'class': 'td left' }, _('当前版本')),
				E('td', { 'class': 'td left' }, release.version || '-')
			]),
			E('tr', { 'class': 'tr' }, [
				E('td', { 'class': 'td left' }, _('目标平台')),
				E('td', { 'class': 'td left' }, release.target || '-')
			]),
			E('tr', { 'class': 'tr' }, [
				E('td', { 'class': 'td left' }, _('rootfs 类型')),
				E('td', { 'class': 'td left' }, release.rootfs_type || '-')
			]),
			E('tr', { 'class': 'tr' }, [
				E('td', { 'class': 'td left' }, _('已安装软件包')),
				E('td', { 'class': 'td left' }, '%d %s'.format(pkgCount, _('个')))
			])
		]);

		this.resultEl = E('div', { 'style': 'margin-top:1em' });

		return E('div', {}, [
			E('h2', {}, _('在线升级（ASU）')),
			E('p', {}, _('通过 Attended Sysupgrade 服务在线构建并安装定制固件镜像。构建过程在远端服务器完成，镜像下载到设备 /tmp 后触发系统升级。')),
			E('div', { 'class': 'cbi-section' }, [
				E('h3', {}, _('设备信息')),
				infoTable
			]),
			E('div', { 'class': 'cbi-section' }, [
				E('h3', {}, _('构建参数')),
				E('div', { 'class': 'cbi-section-node' }, [
					this.formRow(_('ASU 服务器地址'), this.urlWidget),
					this.formRow(_('目标版本'), this.versionWidget),
					this.formRow(_('rootfs 大小 (MB)'), this.rootfsWidget),
					this.formRow(_('文件系统'), this.fsWidget),
					this.formRow(_('附加软件包'), this.pkgWidget,
						_('在已安装软件包之外额外加入镜像的软件包名称')),
					this.formRow(_('保留配置'), this.keepWidget,
						_('升级时保留当前系统配置'))
				]),
				E('div', { 'class': 'cbi-page-actions' }, [
					E('button', {
						'class': 'btn cbi-button cbi-button-positive important',
						'click': ui.createHandlerFn(this, 'handleBuild', data)
					}, [ _('生成固件') ])
				]),
				this.resultEl
			])
		]);
	},

	/* 读取表单并弹出参数预览模态 */
	handleBuild: function(data) {
		const url = (this.urlWidget.getValue() || '').trim().replace(/\/+$/, '');
		const version = (this.versionWidget.getValue() || '').trim();

		if (!url || !version) {
			ui.addNotification(null, E('p', _('请填写 ASU 服务器地址和目标版本。')));
			return;
		}

		const body = this.buildRequest(
			data, version,
			this.rootfsWidget.getValue(),
			this.fsWidget.getValue(),
			L.toArray(this.pkgWidget.getValue())
		);

		if (!body.target || !body.profile) {
			ui.addNotification(null, E('p', _('无法获取设备型号或目标平台信息，请确认系统 board 接口可用。')));
			return;
		}

		/* 提交前预览完整请求体，用户确认后才真正发送 */
		const preview = E('pre', {
			'style': 'font-family:monospace;white-space:pre-wrap;max-height:340px;overflow:auto;text-align:left'
		}, JSON.stringify(body, null, 2));

		ui.showModal(_('请求参数预览'), [
			E('p', {}, _('以下为将发送到 %s 的完整请求体，请确认软件包与配置无误。').format(url)),
			preview,
			E('div', { 'class': 'right' }, [
				E('div', { 'class': 'btn', 'click': ui.hideModal }, _('取消')),
				' ',
				E('button', {
					'class': 'btn cbi-button cbi-button-positive important',
					'click': ui.createHandlerFn(this, function() {
						ui.hideModal();
						this.startBuild(url, body);
					})
				}, [ _('确认并请求构建') ])
			])
		]);
	},

	/* 发起构建请求；202 后启动轮询 */
	startBuild: function(url, body) {
		this.requestHash = null;

		ui.showModal(_('正在提交构建请求…'), [
			E('p', { 'class': 'spinning' }, _('正在向 %s 提交构建请求').format(url))
		]);

		request.request(`${url}/api/v1/build`, {
			method: 'POST',
			content: body
		}).then(function(response) {
			if (response.status == 202) {
				const json = response.json() || {};

				if (!json.request_hash) {
					this.showError(_('构建请求失败'), _('服务端未返回 request_hash。'), '', '');
					return;
				}

				this.requestHash = json.request_hash;

				this.pollFn = L.bind(function() {
					this.pollBuildStatus(url);
				}, this);

				poll.add(this.pollFn, 5);
				poll.start();

				this.showProgress(json);
			}
			else if (response.status == 200) {
				this.showImages(url, response.json() || {});
			}
			else {
				const err = this.parseErrorBody(response);

				this.showError(_('构建请求失败'), err.detail, err.stdout, err.stderr);
			}
		}.bind(this)).catch(function(err) {
			this.showError(_('网络错误'),
				(err && err.message) ? err.message : String(err));
		}.bind(this));
	},

	/* 轮询构建状态：GET /api/v1/build/{request_hash} */
	pollBuildStatus: function(url) {
		request.get(`${url}/api/v1/build/${this.requestHash}`)
			.then(function(response) {
				if (response.status == 202) {
					const json = response.json() || {};

					if (json.imagebuilder_status == 'failed') {
						poll.remove(this.pollFn);

						const err = this.parseErrorBody(response);

						this.showError(_('固件镜像构建失败'), err.detail, err.stdout, err.stderr);
						return;
					}

					this.showProgress(json);
				}
				else if (response.status == 200) {
					poll.remove(this.pollFn);

					this.showImages(url, response.json() || {});
				}
				else {
					poll.remove(this.pollFn);

					const err = this.parseErrorBody(response);

					this.showError(_('构建状态查询失败'), err.detail, err.stdout, err.stderr);
				}
			}.bind(this))
			.catch(function(err) {
				poll.remove(this.pollFn);

				this.showError(_('网络错误'),
					(err && err.message) ? err.message : String(err));
			}.bind(this));
	},

	/* 构建进度模态 */
	showProgress: function(json) {
		let text;

		if (json.queue_position !== undefined)
			text = _('请求已进入构建队列，当前位置 %s').format(json.queue_position);
		else {
			const step = this.steps[json.imagebuilder_status] ||
				[0, json.imagebuilder_status || '-'];

			text = _('进度：%s%% %s').format(step[0], step[1]);
		}

		ui.showModal(_('正在构建固件…'), [
			E('p', { 'class': 'spinning' }, text),
			E('div', { 'class': 'right' },
				E('div', { 'class': 'btn', 'click': ui.hideModal }, _('后台等待')))
		]);
	},

	/* 构建完成：展示镜像列表 */
	showImages: function(url, json) {
		const images = Array.isArray(json.images) ? json.images : [];
		const rows = [];

		for (let i = 0; i < images.length; i++) {
			const image = images[i];
			const imageUrl = `${url}/store/${json.bin_dir}/${image.name}`;
			const sizeMb = image.size ? (image.size / (1024 * 1024)).toFixed(1) : '-';

			rows.push(E('tr', { 'class': 'tr' }, [
				E('td', { 'class': 'td left' }, image.name || '-'),
				E('td', { 'class': 'td left' }, image.filesystem || '-'),
				E('td', { 'class': 'td left' }, '%s MB'.format(sizeMb)),
				E('td', { 'class': 'td left' }, E('code', {}, image.sha256 || '-')),
				E('td', { 'class': 'td left cbi-section-actions' }, [
					E('a', { 'href': imageUrl, 'target': '_blank', 'rel': 'noopener' }, _('下载链接')),
					' ',
					E('button', {
						'class': 'btn cbi-button',
						'click': ui.createHandlerFn(this, 'handleFetch', imageUrl, image.sha256 || '')
					}, [ _('下载并校验') ])
				])
			]));
		}

		const table = E('table', { 'class': 'table' }, [
			E('tr', { 'class': 'tr table-titles' }, [
				E('th', { 'class': 'th left' }, _('镜像名称')),
				E('th', { 'class': 'th left' }, _('文件系统')),
				E('th', { 'class': 'th left' }, _('大小')),
				E('th', { 'class': 'th left' }, _('SHA256')),
				E('th', { 'class': 'th left' }, _('操作'))
			])
		].concat(rows));

		ui.showModal(_('固件镜像构建完成'), [
			E('p', {}, _('版本：%s，镜像已生成，可直接安装或先手动下载。').format(json.version_number || '-')),
			E('div', { 'class': 'cbi-map' }, table),
			E('div', { 'class': 'right' },
				E('div', { 'class': 'btn', 'click': ui.hideModal }, _('关闭')))
		]);
	},

	/* 通过 fetch-image.sh 将镜像下载到设备 /tmp 并校验 sha256；
	   脚本缺失或执行失败时降级为仅展示下载链接 */
	handleFetch: function(imageUrl, sha256) {
		ui.showModal(_('正在下载镜像…'), [
			E('p', { 'class': 'spinning' },
				_('正在将镜像下载到设备 %s 并校验 SHA256…').format(this.imagePath))
		]);

		fs.exec(this.fetchScript, [imageUrl, sha256])
			.then(function(res) {
				res = res || {};

				if (res.code === 0) {
					this.showInstall(sha256);
					return;
				}

				/* 脚本存在但执行失败：展示 stderr 并保留下载链接 */
				this.showError(_('镜像下载失败'),
					_('脚本退出码 %d。镜像未通过校验，请勿手动安装。').format(res.code),
					res.stdout || '', res.stderr || '');
			}.bind(this))
			.catch(function(err) {
				/* fs.exec 被拒绝（脚本不存在或 ACL 未放行）时降级：只展示下载链接 */
				const msg = (err && err.message) ? err.message : String(err);

				ui.showModal(_('镜像下载助手不可用'), [
					E('p', {}, _('无法调用设备端下载脚本（%s）。').format(msg)),
					E('p', {}, _('可先在浏览器手动下载镜像，再通过「系统 - 备份与升级」上传安装：')),
					E('p', {}, E('a', { 'href': imageUrl, 'target': '_blank', 'rel': 'noopener' }, imageUrl)),
					E('div', { 'class': 'right' },
						E('div', { 'class': 'btn', 'click': ui.hideModal }, _('关闭')))
				]);
			}.bind(this));
	},

	/* 下载校验完成：展示安装确认模态 */
	showInstall: function(sha256) {
		const keep = E('input', { 'type': 'checkbox' });

		keep.checked = true;

		ui.showModal(_('镜像已就绪'), [
			E('p', {}, _('镜像已下载到设备 %s 并通过 SHA256 校验。').format(this.imagePath)),
			E('p', {}, E('code', {}, sha256 || '-')),
			E('p', { 'class': 'alert-message warning' },
				_('点击「安装固件」后将写入镜像并自动重启设备，期间请勿断开电源。')),
			E('p', {}, E('label', {}, [
				keep, ' ',
				_('保留当前系统配置（keep settings）')
			])),
			E('div', { 'class': 'right' }, [
				E('div', { 'class': 'btn', 'click': ui.hideModal }, _('取消')),
				' ',
				E('button', {
					'class': 'btn cbi-button cbi-button-positive important',
					'click': ui.createHandlerFn(this, 'handleInstall', keep.checked)
				}, [ _('安装固件') ])
			])
		]);
	},

	/* 触发系统升级（与 attendedsysupgrade 相同的 ubus 调用） */
	handleInstall: function(keep) {
		ui.showModal(_('正在安装固件…'), [
			E('div', { 'class': 'spinning' }, [
				E('p', {}, _('正在写入 sysupgrade 镜像，完成后系统将自动重启。')),
				E('p', {}, _('请稍候，页面将在设备恢复在线后自动跳转。'))
			])
		]);

		return this.callUpgradeStart(keep)
			.then(function() {
				ui.awaitReconnect();
			})
			.catch(function(err) {
				this.showError(_('安装失败'),
					(err && err.message) ? err.message : String(err));
			}.bind(this));
	},

	/* 纯手工页面，不参与 Map 保存流程 */
	handleSave: null,
	handleSaveApply: null,
	handleReset: null
});
