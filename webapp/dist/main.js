/* Google Meet plugin for Mattermost (com.lifology.googlemeet) - hand-written, no build step. */
(function () {
    'use strict';

    var PLUGIN_ID = 'com.lifology.googlemeet';

    function basePath() {
        return (window.basename || '').replace(/\/$/, '');
    }

    function csrfToken() {
        var m = document.cookie.match(/(?:^|;\s*)MMCSRF=([^;]+)/);
        return m ? decodeURIComponent(m[1]) : '';
    }

    function startMeeting(channelId, rootId) {
        return fetch(basePath() + '/plugins/' + PLUGIN_ID + '/api/v1/meetings', {
            method: 'POST',
            credentials: 'same-origin',
            headers: {
                'Content-Type': 'application/json',
                'X-Requested-With': 'XMLHttpRequest',
                'X-CSRF-Token': csrfToken(),
            },
            body: JSON.stringify({channel_id: channelId, root_id: rootId || ''}),
        }).then(function (res) {
            return res.json().catch(function () { return {}; }).then(function (data) {
                return {status: res.status, data: data};
            });
        });
    }

    // Cached connection state, so the click handler can open the Google
    // connect page synchronously (pop-up blockers allow that) without first
    // opening an empty tab.
    var status = {connected: null, connectUrl: basePath() + '/plugins/' + PLUGIN_ID + '/oauth/connect'};

    function refreshStatus() {
        return fetch(basePath() + '/plugins/' + PLUGIN_ID + '/api/v1/status', {
            credentials: 'same-origin',
            headers: {'X-Requested-With': 'XMLHttpRequest'},
        }).then(function (res) {
            return res.ok ? res.json() : null;
        }).then(function (data) {
            if (data) {
                status.connected = Boolean(data.connected);
                if (data.connect_url) {
                    status.connectUrl = data.connect_url;
                }
            }
        }).catch(function () { /* keep previous state */ });
    }

    function openConnect() {
        // Re-check when the user comes back from Google.
        var onFocus = function () {
            window.removeEventListener('focus', onFocus);
            refreshStatus();
        };
        window.addEventListener('focus', onFocus);
        window.open(status.connectUrl, '_blank', 'noopener');
    }

    function onClick(channel) {
        if (!channel || !channel.id) {
            return;
        }
        if (status.connected === false) {
            openConnect();
            return;
        }
        startMeeting(channel.id).then(function (r) {
            if (r.status === 200 && r.data.meeting_link) {
                status.connected = true;
                // Opened right after the click, so browsers usually allow it.
                // If it is blocked, the link is in the channel post anyway.
                window.open(r.data.meeting_link, '_blank', 'noopener');
                return;
            }
            if (r.status === 401 && r.data.connect_url) {
                status.connected = false;
                status.connectUrl = r.data.connect_url;
                openConnect();
                return;
            }
            window.alert('Could not start Google Meet: ' + (r.data.error || ('HTTP ' + r.status)));
        }).catch(function (e) {
            window.alert('Could not start Google Meet: ' + e);
        });
    }

    function Icon() {
        var React = window.React;
        return React.createElement('i', {
            className: 'icon icon-video-outline',
            style: {fontSize: '18px'},
            'aria-label': 'Google Meet',
        });
    }

    function PluginClass() {}
    PluginClass.prototype.initialize = function (registry) {
        var React = window.React;
        refreshStatus();
        registry.registerChannelHeaderButtonAction(
            React.createElement(Icon),
            onClick,
            'Google Meet',
            'Start a Google Meet meeting'
        );
    };
    PluginClass.prototype.uninitialize = function () {};

    window.registerPlugin(PLUGIN_ID, new PluginClass());
})();
