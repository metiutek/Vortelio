# Chat with a home server

Install the same LAN-capable Vortelio build on both computers. Only the server needs the model files and llama.cpp. Use a trusted private network. HTTP carries the key and conversation in clear text. For an untrusted network use a VPN or HTTPS reverse proxy. Do not forward the port from your router.

## Server PC

In PowerShell, from the folder containing the new executable, run

```powershell
.\vortelio.exe list
$env:VORTELIO_SERVER_KEY = .\vortelio.exe remote keygen
$env:VORTELIO_SERVER_KEY
.\vortelio.exe serve --remote --port 11500
```

The third line displays the key privately in your terminal. Share it only with trusted clients. Keep the terminal open. Generating another key and restarting invalidates the old one. On Linux or macOS use `export VORTELIO_SERVER_KEY="$(vortelio remote keygen)"` and `vortelio serve --remote`.

If needed, download an LLM on the server first, for example `vortelio pull llm/qwen3.5:4b`. Use the printed LAN address. To select a specific interface, add `--host 192.168.1.20` with that PC's actual address. Ctrl+C stops the foreground service. For background operation use `--bg` with the environment variable and stop from the same shell with `vortelio stop --port 11500` when listening on all interfaces.

## Main PC

- **Terminal menu** — run `vortelio`, choose **Remote server (LAN)**, enter the URL and key, then select an LLM and automatic or CPU execution. Use the arrows or j/k, g/G for first/last and Esc to go back. Type `/clear` to reset the conversation or `/exit` to return to the model list.
- **Web UI** — run `vortelio gui` locally. In **Settings → Remote Server** enter the URL and key and choose **Test & connect**. Enable **Use server CPU** before connecting for CPU inference on the next model load. Pick a model under **LAN** in Assistant. Local and cloud models remain available. The connection is stored in this browser tab. Use **Clear** to disconnect. Switching models in an existing chat shares the conversation with the chosen model. Start a fresh chat for unrelated content.
- **Commands** — use the exact model reference returned by `remote list`. When prompted, paste the key. For unattended commands set `VORTELIO_REMOTE_KEY` in the client process environment.

```powershell
.\vortelio.exe remote status http://192.168.1.20:11500
.\vortelio.exe remote list http://192.168.1.20:11500
.\vortelio.exe remote run http://192.168.1.20:11500 llm/qwen3.5:4b "Hello"
.\vortelio.exe remote run http://192.168.1.20:11500 llm/qwen3.5:4b --cpu --max-tokens 64 "Hello"
```

Omit the prompt for streaming interactive chat. The terminal keeps up to 20 previous turns in memory. The web UI's normal local chat history preferences still apply. The LAN server does not append native chat requests to its history. OpenAI clients can use `/v1/models` and `/v1/chat/completions` with the same Bearer key.

## Troubleshooting

- **401** — check the server key. The server and client variables have different names.
- **Connection refused** — check the displayed IP and port. If a local GUI already uses 11500 on the server, choose another port such as 11502. Check that the firewall allows this application on the private network.
- **Empty list** — check `vortelio list` on the server under the account running the service. Only installed LLMs appear.
- **Slow first reply** — the server must load the model first. Try a smaller model or restart the server and try the CPU command above. A previously loaded model can stay resident.
- **Compatibility** — LAN mode is for text chat. Model downloads, deletion, agent tools, account management and media generation remain on the owning computer. Keys in query strings are not accepted. The old browser setting must be re-entered.
