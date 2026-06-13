let ws = null;
let activePort = null;

function connectWS() {
    console.log("[chatR Background] Connecting to Go WebSocket bridge...");

    // Use ws:// (plain WebSocket) to connect to the local Go server.
    // If LibreWolf/Firefox HTTPS-Only mode upgrades this to wss://, the
    // user needs to set dom.security.https_only_mode.upgrade_local = false
    // in about:config, or add 127.0.0.1 to the HTTPS-Only exceptions.
    const url = "ws://127.0.0.1:3080/ws";

    try {
        ws = new WebSocket(url);
    } catch (e) {
        console.error("[chatR Background] WebSocket constructor failed:", e);
        notifyPortStatus("bridge_disconnected");
        setTimeout(connectWS, 5000);
        return;
    }

    ws.onopen = () => {
        console.log("[chatR Background] Connected to Go bridge!");
        notifyPortStatus("bridge_connected");
    };

    ws.onmessage = (event) => {
        console.log("[chatR Background] Received from Go:", event.data);
        if (activePort) {
            try {
                activePort.postMessage(JSON.parse(event.data));
            } catch (e) {
                console.error("[chatR Background] Failed to parse/relay message:", e);
            }
        } else {
            console.warn("[chatR Background] No active content script port to relay prompt.");
        }
    };

    ws.onclose = (event) => {
        const reason = event.wasClean
            ? `clean close (code ${event.code})`
            : `unexpected close (code ${event.code})`;
        console.log(`[chatR Background] Disconnected from Go: ${reason}. Reconnecting in 3s...`);
        notifyPortStatus("bridge_disconnected");
        ws = null;
        setTimeout(connectWS, 3000);
    };

    ws.onerror = (err) => {
        // Note: Browser WebSocket onerror provides almost no detail.
        // If the URL shows wss:// in the console error, HTTPS-Only mode is
        // upgrading the connection. The fix is:
        //   about:config → dom.security.https_only_mode.upgrade_local = false
        console.error("[chatR Background] WebSocket error:", err);
        // onclose will fire after onerror, so reconnection happens there
    };
}

function notifyPortStatus(status) {
    if (activePort) {
        activePort.postMessage({ event: "status_update", status });
    }
}

// Handle connections from content scripts (tabs)
chrome.runtime.onConnect.addListener((port) => {
    if (port.name !== "chatr-bridge-port") return;

    console.log("[chatR Background] Content script connected.");
    activePort = port;

    // Send current WebSocket status to new port
    if (ws && ws.readyState === WebSocket.OPEN) {
        port.postMessage({ event: "status_update", status: "bridge_connected" });
    } else {
        port.postMessage({ event: "status_update", status: "bridge_disconnected" });
    }

    port.onMessage.addListener((msg) => {
        console.log("[chatR Background] Received from Content Script:", msg);
        if (ws && ws.readyState === WebSocket.OPEN) {
            ws.send(JSON.stringify(msg));
        } else {
            console.error("[chatR Background] Cannot send message; Go WebSocket bridge is offline.");
            port.postMessage({ event: "error", message: "Go WebSocket server is offline." });
        }
    });

    port.onDisconnect.addListener(() => {
        console.log("[chatR Background] Content script disconnected.");
        if (activePort === port) {
            activePort = null;
        }
    });
});

// Initial connection
connectWS();
