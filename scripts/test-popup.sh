#!/bin/bash
# Run a temporary extension with synthetic data in an isolated GNOME Shell 50.
set -eu
cd "$(dirname "$0")/.."
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
export HOME="$tmp" XDG_RUNTIME_DIR="$tmp" XDG_CONFIG_HOME="$tmp/config"
export XDG_DATA_HOME="$tmp/data" XDG_CACHE_HOME="$tmp/cache" GSETTINGS_BACKEND=keyfile
unset WAYLAND_DISPLAY DISPLAY
dir="$XDG_DATA_HOME/gnome-shell/extensions/ai-quota@aiquota"
mkdir -p "$dir"
cp gnome/ai-quota@aiquota/* "$dir/"
cat >"$tmp/probe" <<'JS'
        const menu = indicator.menu;
        const quit = this._refreshButton.get_parent().get_last_child();
        const scroll = this._body.get_parent().vadjustment;
        let clicked = false;
        this._quit = () => { clicked = true; };
        const later = fn => GLib.timeout_add(GLib.PRIORITY_DEFAULT, 600, () => {
            try { fn(); } catch (err) { printerr('FAIL', err); global.context.terminate(); }
            return GLib.SOURCE_REMOVE;
        });
        const metric = {label: 'Weekly', used_percent: 25, resets_at: new Date()};
        const run = () => later(() => {
            Main.overview.hide();
            later(() => {
                this._render([{provider_name: 'Test', status: 'ok', metrics: Array(25).fill(metric)}]);
                menu.open(false);
                later(() => {
                    const height = menu.actor.height;
                    printerr('QUOTA', menu.actor.get_transformed_position(), global.stage.height, height, scroll.upper, scroll.page_size);
                    if (scroll.upper <= scroll.page_size || menu.actor.get_transformed_position()[1] + height > global.stage.height)
                        throw Error('overflow');
                    scroll.value = scroll.upper;
                    later(() => {
                        const [x,y] = quit.get_transformed_position();
                        const target = global.stage.get_actor_at_pos(Clutter.PickMode.REACTIVE, x + quit.width / 2, y + quit.height / 2);
                        printerr('BUTTON', x, y, quit.width, quit.height, target, scroll.value);
                        if (!scroll.value || !quit.contains(target)) throw Error('quit unreachable');
                        quit.emit('clicked', 1);
                        this._render([]);
                        later(() => {
                            printerr('SHORT', menu.actor.height, scroll.value, clicked);
                            if (!clicked || menu.actor.height >= height || scroll.value !== 0) throw Error('short list');
                            printerr('PASS AIQuota');
                            global.context.terminate();
                        });
                    });
                });
            });
        });
        if (Main.layoutManager._startingUp)
            Main.layoutManager.connect("startup-complete", run);
        else
            run();
JS
sed -i "/this\._startService();/r $tmp/probe
/this\._startService();/,/^    }$/ { /^    }$/!d; }" "$dir/extension.js"
gsettings set org.gnome.shell enabled-extensions "['ai-quota@aiquota']"
gsettings set org.gnome.shell welcome-dialog-last-shown-version "'50.1'"
timeout 45 dbus-run-session -- gnome-shell --headless --virtual-monitor="${1:-1024x600}" --no-x11 >"$tmp/log" 2>&1 &&
    grep '^PASS AIQuota' "$tmp/log" || { cat "$tmp/log" >&2; exit 1; }
