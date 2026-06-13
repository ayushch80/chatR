(function() {
    console.log("[chatR Content] Content script loaded. Connecting to background relay...");

    let port = null;
    let observer = null;
    let isGenerating = false;

    function connectToBackground() {
        port = chrome.runtime.connect({ name: "chatr-bridge-port" });

        port.onMessage.addListener((msg) => {
            console.log("[chatR Content] Received from background:", msg);
            switch (msg.event) {
                case "send_prompt":
                    handleSendPrompt(msg.prompt);
                    break;
                case "status_update":
                    console.log("[chatR Content] Go server connection status:", msg.status);
                    break;
                case "error":
                    console.error("[chatR Content] Relayed error:", msg.message);
                    break;
            }
        });

        port.onDisconnect.addListener(() => {
            console.log("[chatR Content] Background script port disconnected. Retrying in 3 seconds...");
            cleanupObserver();
            setTimeout(connectToBackground, 3000);
        });
    }

    function cleanupObserver() {
        if (observer) {
            observer.disconnect();
            observer = null;
        }
    }

    function handleSendPrompt(prompt) {
        console.log("[chatR Content] Processing prompt:", prompt);
        
        // 1. Locate textarea (handles contenteditable div and standard textarea)
        const textarea = document.querySelector("#prompt-textarea") || document.querySelector("textarea");
        if (!textarea) {
            sendError("Textarea not found on page. Make sure you are logged in and on the ChatGPT chat interface.");
            return;
        }

        // 2. Set value & trigger React/DOM events
        if (textarea.tagName === "DIV" || textarea.getAttribute("contenteditable") === "true") {
            textarea.focus();
            textarea.innerHTML = "";
            // Escape HTML and replace newlines with <br> to preserve them in contenteditable
            const escapedHtml = prompt
                .replace(/&/g, "&amp;")
                .replace(/</g, "&lt;")
                .replace(/>/g, "&gt;")
                .replace(/"/g, "&quot;")
                .replace(/'/g, "&#039;")
                .replace(/\n/g, "<br>");
            document.execCommand("insertHTML", false, escapedHtml);
        } else {
            textarea.value = prompt;
            textarea.dispatchEvent(new Event("input", { bubbles: true }));
            textarea.dispatchEvent(new Event("change", { bubbles: true }));
        }

        // 3. Locate send button and click it
        setTimeout(() => {
            const sendBtn = document.querySelector('button[data-testid="send-button"]') || 
                            document.querySelector('button[aria-label="Send message"]') ||
                            textarea.parentElement.querySelector("button");

            if (!sendBtn) {
                sendError("Send button not found.");
                return;
            }

            if (sendBtn.disabled) {
                setTimeout(() => {
                    sendBtn.click();
                    startMonitoring();
                }, 150);
            } else {
                sendBtn.click();
                startMonitoring();
            }
        }, 150);
    }

    function startMonitoring() {
        cleanupObserver();
        isGenerating = true;
        let lastText = "";
        
        console.log("[chatR Content] Started monitoring for response...");

        const targetNode = document.body;
        const config = { childList: true, subtree: true, characterData: true };

        observer = new MutationObserver((mutations) => {
            const assistantBlocks = document.querySelectorAll('div[data-message-author-role="assistant"]');
            if (assistantBlocks.length === 0) return;

            const latestBlock = assistantBlocks[assistantBlocks.length - 1];
            const contentContainer = latestBlock.querySelector(".markdown") || latestBlock;
            const currentText = contentContainer.innerText || contentContainer.textContent || "";

            if (currentText !== lastText) {
                if (currentText.startsWith(lastText)) {
                    const delta = currentText.slice(lastText.length);
                    lastText = currentText;
                    if (delta) {
                        sendEvent("token_delta", { text: delta });
                    }
                } else {
                    lastText = currentText;
                    sendEvent("correction", { text: currentText });
                }
            }

            // Check if generation is finished
            const stopBtn = document.querySelector('button[aria-label="Stop generating"]') || 
                            document.querySelector('button[data-testid="stop-button"]') ||
                            document.querySelector('button[aria-label="Stop streaming"]');
            
            if (!stopBtn && lastText.length > 0 && isGenerating) {
                isGenerating = false;
                console.log("[chatR Content] Response complete. Text length:", lastText.length);

                // Read the final rendered text from the UI to check for any mismatch
                const assistantBlocks = document.querySelectorAll('div[data-message-author-role="assistant"]');
                let finalUIText = lastText;
                if (assistantBlocks.length > 0) {
                    const latestBlock = assistantBlocks[assistantBlocks.length - 1];
                    const contentContainer = latestBlock.querySelector(".markdown") || latestBlock;
                    finalUIText = contentContainer.innerText || contentContainer.textContent || "";
                    if (finalUIText && finalUIText !== lastText) {
                        console.log("[chatR Content] UI mismatch detected. Stream length:", lastText.length, "UI length:", finalUIText.length);
                        sendEvent("correction", { text: finalUIText });
                    }
                }

                sendEvent("done", { text: finalUIText });
                cleanupObserver();
            }
        });

        observer.observe(targetNode, config);
        
        setTimeout(() => {
            if (isGenerating && lastText === "") {
                isGenerating = false;
                sendError("Generation timed out (no response detected).");
                cleanupObserver();
            }
        }, 30000);
    }

    function sendEvent(event, data) {
        if (port) {
            port.postMessage({ event, ...data });
        }
    }

    function sendError(message) {
        console.error("[chatR Content] Error:", message);
        sendEvent("error", { message });
    }

    // Connect to background script
    connectToBackground();
})();
