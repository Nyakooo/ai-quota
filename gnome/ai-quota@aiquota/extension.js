import Clutter from 'gi://Clutter';
import Gio from 'gi://Gio';
import GLib from 'gi://GLib';
import St from 'gi://St';
import { Extension } from 'resource:///org/gnome/shell/extensions/extension.js';
import * as Main from 'resource:///org/gnome/shell/ui/main.js';
import * as PanelMenu from 'resource:///org/gnome/shell/ui/panelMenu.js';
import * as PopupMenu from 'resource:///org/gnome/shell/ui/popupMenu.js';

const BUS_NAME = 'io.github.nyakooo.AIQuota';
const OBJECT_PATH = '/io/github/nyakooo/AIQuota';
const INTERFACE = 'io.github.nyakooo.AIQuota1';
const REFRESH_SECONDS = 30;

export default class AIQuotaExtension extends Extension {
    enable() {
        this._indicator = new PanelMenu.Button(0.0, 'AIQuota');
        this._indicator.add_style_class_name('aiquota-panel-button');
        this._indicator.menu.box.add_style_class_name('aiquota-popup');
        this._indicator.add_child(new St.Icon({
            gicon: new Gio.FileIcon({file: this.dir.get_child('ai-quota-symbolic.svg')}),
            style_class: 'system-status-icon',
        }));
        Main.panel.addToStatusArea(this.uuid, this._indicator);
        this._refreshing = false;
        this._snapshots = [];
        this._addHeading();
        this._body = new St.BoxLayout({
            orientation: Clutter.Orientation.VERTICAL,
            style_class: 'aiquota-body',
        });
        this._indicator.menu.box.add_child(new St.ScrollView({
            child: this._body,
            hscrollbar_policy: St.PolicyType.NEVER,
            vscrollbar_policy: St.PolicyType.AUTOMATIC,
            overlay_scrollbars: true,
        }));
        this._showLoading();
        const indicator = this._indicator;
        this._startService();

        Gio.DBusProxy.new_for_bus(
            Gio.BusType.SESSION,
            Gio.DBusProxyFlags.NONE,
            null,
            BUS_NAME,
            OBJECT_PATH,
            INTERFACE,
            null,
            (source, result) => {
                if (indicator !== this._indicator)
                    return;
                try {
                    this._proxy = Gio.DBusProxy.new_for_bus_finish(result);
                    this._signalId = this._proxy.connect('g-signal', (_proxy, _sender, name, parameters) => {
                        if (name === 'SnapshotChanged') {
                            this._refreshing = false;
                            if (this._refreshTimeoutId) {
                                GLib.source_remove(this._refreshTimeoutId);
                                this._refreshTimeoutId = 0;
                            }
                            this._render(JSON.parse(parameters.deep_unpack()[0]));
                        }
                    });
                    this._loadSnapshot();
                } catch (error) {
                    this._showCoreUnavailable(error.message);
                }
            });

        this._pollId = GLib.timeout_add_seconds(
            GLib.PRIORITY_DEFAULT,
            REFRESH_SECONDS,
            () => {
                this._loadSnapshot();
                return GLib.SOURCE_CONTINUE;
            });
    }

    disable() {
        if (this._pollId) {
            GLib.source_remove(this._pollId);
            this._pollId = 0;
        }
        if (this._refreshTimeoutId) {
            GLib.source_remove(this._refreshTimeoutId);
            this._refreshTimeoutId = 0;
        }
        if (this._signalId) {
            this._proxy.disconnect(this._signalId);
            this._signalId = 0;
        }
        this._proxy = null;
        this._indicator?.destroy();
        this._indicator = null;
        this._body = null;
        this._refreshButton = null;
    }

    _startService() {
        // An enabled extension is loaded again at GNOME login.
        try {
            Gio.Subprocess.new(
                ['systemctl', '--user', 'start', 'ai-quota.service'], Gio.SubprocessFlags.NONE);
        } catch (error) {
            this._showCoreUnavailable(error.message);
        }
    }

    _loadSnapshot() {
        if (!this._proxy)
            return;
        this._proxy.call(
            'GetSnapshot',
            null,
            Gio.DBusCallFlags.NONE,
            5000,
            null,
            (proxy, result) => {
                if (proxy !== this._proxy)
                    return;
                try {
                    const response = proxy.call_finish(result);
                    const snapshots = JSON.parse(response.deep_unpack()[0]);
                    this._render(snapshots);
                } catch (error) {
                    this._showCoreUnavailable(error.message);
                }
            });
    }

    _requestRefresh() {
        if (this._refreshing)
            return;
        if (!this._proxy) {
            this._showLoading();
            return;
        }
        this._refreshing = true;
        this._render(this._snapshots ?? []);
        this._proxy.call(
            'Refresh',
            new GLib.Variant('(s)', ['']),
            Gio.DBusCallFlags.NONE,
            5000,
            null,
            (proxy, result) => {
                if (proxy !== this._proxy)
                    return;
                try {
                    proxy.call_finish(result);
                } catch (error) {
                    this._refreshing = false;
                    if (this._refreshTimeoutId) {
                        GLib.source_remove(this._refreshTimeoutId);
                        this._refreshTimeoutId = 0;
                    }
                    this._showCoreUnavailable(error.message);
                }
            });
        this._refreshTimeoutId = GLib.timeout_add_seconds(
            GLib.PRIORITY_DEFAULT,
            30,
            () => {
                this._refreshing = false;
                this._refreshTimeoutId = 0;
                this._loadSnapshot();
                return GLib.SOURCE_REMOVE;
            });
    }

    _clearBody() {
        this._refreshButton.label = this._refreshing ? '刷新中…' : '刷新';
        this._refreshButton.reactive = !this._refreshing;
        this._refreshButton.can_focus = !this._refreshing;
        this._body.destroy_all_children();
    }

    _showLoading() {
        this._clearBody();
        this._addMessage('Starting the local usage service…');
    }

    _showCoreUnavailable(message) {
        if (!this._indicator)
            return;
        this._clearBody();
        this._addMessage('Usage service unavailable');
        if (message)
            this._addMessage(message, 'aiquota-reset');
    }

    _render(snapshots) {
        if (!this._indicator)
            return;
        this._snapshots = snapshots;
        this._clearBody();

        if (!snapshots.length) {
            this._addMessage('No provider snapshots yet.');
        } else {
            for (const [index, snapshot] of snapshots.entries()) {
                if (index > 0)
                    this._body.add_child(new St.Widget({style_class: 'aiquota-divider'}));
                this._addProvider(snapshot);
            }
        }
    }

    _addHeading() {
        const row = new PopupMenu.PopupBaseMenuItem({
            reactive: false,
            can_focus: false,
            style_class: 'aiquota-heading',
        });
        row.add_child(new St.Label({
            text: 'AIQuota',
            x_expand: true,
            y_align: Clutter.ActorAlign.CENTER,
        }));
        this._refreshButton = new St.Button({style_class: 'button'});
        this._refreshButton.connect('clicked', () => this._requestRefresh());
        row.add_child(this._refreshButton);
        const quit = new St.Button({label: '退出', style_class: 'button', can_focus: true});
        quit.connect('clicked', () => this._quit());
        row.add_child(quit);
        this._indicator.menu.addMenuItem(row);
    }

    _quit() {
        try {
            const process = Gio.Subprocess.new(
                ['systemctl', '--user', 'stop', 'ai-quota.service'], Gio.SubprocessFlags.NONE);
            process.wait_check_async(null, (subprocess, result) => {
                if (!this._indicator)
                    return;
                try {
                    subprocess.wait_check_finish(result);
                    Main.extensionManager.disableExtension(this.uuid);
                } catch (error) {
                    this._addMessage(`退出失败：${error.message}`, 'aiquota-reset');
                }
            });
        } catch (error) {
            this._addMessage(`退出失败：${error.message}`, 'aiquota-reset');
        }
    }

    _addProvider(provider) {
        const statusClass = ['ok', 'warning', 'critical', 'unknown', 'error']
            .includes(provider.status) ? provider.status : 'unknown';
        const title = new St.BoxLayout({style_class: 'aiquota-provider-title'});
        title.add_child(new St.Label({text: provider.provider_name, x_expand: true}));
        title.add_child(new St.Label({
            text: provider.stale ? '已过期' : provider.status,
            style_class: `aiquota-status ${provider.stale ? 'stale' : statusClass}`,
        }));
        this._body.add_child(title);

        for (const metric of provider.metrics ?? [])
            this._addMetric(metric, statusClass);

        if (!provider.metrics?.length)
            this._addMessage(provider.error ?? 'Waiting for provider data…');
        else if (provider.error) {
            this._addMessage(provider.error, 'aiquota-reset');
            if (provider.stale && provider.fetched_at)
                this._addMessage(`上次更新 ${new Date(provider.fetched_at).toLocaleString()}`, 'aiquota-reset');
        }
    }

    _addMetric(metric, providerStatus) {
        const content = new St.BoxLayout({
            orientation: Clutter.Orientation.VERTICAL,
            style_class: 'aiquota-metric',
        });
        const line = new St.BoxLayout({x_expand: true, style_class: 'aiquota-metric-line'});
        const label = new St.Label({text: metric.label, x_expand: true});
        label.clutter_text.line_wrap = true;
        line.add_child(label);

        if (metric.used_percent !== null && metric.used_percent !== undefined) {
            const used = Math.max(0, Math.min(100, metric.used_percent));
            const remaining = metric.remaining !== null && metric.remaining !== undefined
                ? Math.round(metric.remaining)
                : 100 - Math.round(used);
            line.add_child(new St.Label({
                text: `剩余 ${remaining}% · 已用 ${Math.round(used)}%`,
            }));
            const track = new St.Widget({style_class: 'aiquota-track'});
            const fill = new St.Widget({style_class: `aiquota-fill ${providerStatus}`});
            track.connect('notify::width', () => {
                fill.set_width(Math.round(track.width * used / 100));
            });
            track.add_child(fill);
            content.add_child(line);
            content.add_child(track);
        } else if (metric.remaining !== null && metric.remaining !== undefined) {
            line.add_child(new St.Label({text: `Remaining ${metric.remaining} ${metric.unit}`}));
            content.add_child(line);
        } else {
            content.add_child(line);
        }

        const resetText = metric.resets_at
            ? `Resets ${new Date(metric.resets_at).toLocaleString()}`
            : null;
        if (resetText)
            content.add_child(new St.Label({text: resetText, style_class: 'aiquota-reset'}));

        this._body.add_child(content);
    }

    _addMessage(message, styleClass = '') {
        const label = new St.Label({text: message, style_class: styleClass});
        label.clutter_text.line_wrap = true;
        this._body.add_child(label);
    }
}
