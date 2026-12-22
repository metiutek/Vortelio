# Changelog

All notable changes to this project. Format: [Keep a Changelog](https://keepachangelog.com/en/1.1.0/). Versioning: [SemVer](https://semver.org).

## [0.4.11] — 2026-12-22
### Removed
- **The Vortelio account**: sign-in, cloud-saved chats, plans, Stripe checkout and the OpenRouter proxy are gone from the app. It opens straight into the chat; local chats and cloud models with your own API key work as before. The Windows binary goes from 41.8 MB to 15.5 MB. Settings of older versions found in `config.json` are kept.
### Security
- Web pages from other sites can no longer drive the local server (Host, Origin and Sec-Fetch-Site are checked). Origins you trust go in `allow_origins`.
- A crafted model or skill name can no longer reach files outside its folder.
- Keys, webhooks and the audit log are written readable by the owner only; the audit log is rotated at 5 MB.
### Fixed
- Ollama API: `/api/generate` accepts bare names (`mistral:7b`) and loads or unloads on an empty prompt; `keep_alive`, `think` levels, `done_reason`, Modelfile parsing and token counts follow Ollama.
- OpenAI API: `usage`, `stop`, `max_completion_tokens`, penalties, `reasoning_effort`, `tool_choice` and `stream_options` are honoured; streams end with a single final chunk.
- A JSON schema is now enforced, also with templates that close the reasoning block in the prompt.
- A busy model is no longer unloaded in the middle of an answer; a crashed llama-server is reported.
- MCP: sessions, reconnection after a server dies, and no blocking while a tool runs.
- Removing a model keeps weights shared with another model.
- On phones the sidebar can be opened from every page and closes after a choice; the Auto-save switch in Settings is visible again.
- Text that was Italian in the English interface is English, and the Italian translation covers Tools, advanced settings, MCP, CrewAI and the model catalog.
### Changed
- Sampling defaults stored in a GGUF file are used when you do not set your own.
- The page is compressed and cached. Go dependencies updated.

## [0.4.10] — 2026-12-16
### Added
- Use a Vortelio server from another computer on the LAN (`vortelio serve --remote`, see `docs/lan.md`).
- The launcher verifies downloaded binaries against `SHA256SUMS.txt`.

## [0.4.9] — 2026-11-30
### Added
- **Task list for mixed workloads**: a button in the chat top bar shows what is running right now — chat, Whisper transcription, speech, images, video — with the model, its state and how long it has been going. When a job holds the GPU (e.g. Whisper transcribing a long file), a chat that needs it shows **"Waiting for GPU memory — Transcribing · Whisper …"** in the list and under the reply, instead of a silent "Loading the model…". New endpoint `GET /api/activity`.
### Fixed
- **Starting a chat no longer kills a transcription in progress.** Freeing the GPU for the chat stopped the audio engine even while it was busy, so a long Whisper transcription was cut off. The chat (and image/video jobs) now wait for audio, image and video jobs on the GPU to finish, then take it; picking another model cancels the wait. An idle persistent Whisper worker now gives its GPU memory back too.

## [0.4.8] — 2026-11-28
### Fixed
- **Models now use the GPU they have instead of silently falling back to the CPU**, so a faster PC actually runs them faster:
  - MoE models (e.g. LFM2.5-8B-A1B, Qwen MoE): Vortelio kept only the layer count from `llama-fit-params` and dropped its `-ot …exps=CPU` override, so every expert was pushed onto the GPU, the load ran out of memory and was retried on the CPU. The full fitted placement is now passed to llama-server (experts in RAM, the rest on the GPU). Measured: LFM2.5-8B-A1B Q8 (9 GB) on a 4 GB GTX 1650 → 25 tok/s on the GPU.
  - Large models (a 27B is ~17 GB) read from a slower disk took longer than the fixed 180 s load timeout; the GPU load was then killed and restarted CPU-only. The timeout now scales with the model size, and a timeout is reported instead of retried on the CPU.
  - An NVIDIA GPU is detected even when `nvidia-smi` is not on PATH (System32 / NVSMI are checked), and a CPU-only llama.cpp install on a machine with a GPU is replaced by the CUDA (or Vulkan) build on the next update check.

## [0.4.7] — 2026-11-27
### Security
- **Updates and downloads now use the repository's current address** (`github.com/metiutek/Vortelio`). The updater (install spec, latest-release check, version check) and the pip launcher (binary download for Linux/macOS) still pointed at the old account name `metiu1`, which only worked through GitHub's rename redirect: if that name were ever registered by someone else, updates would have come from their repository. All links in the docs, issue templates and website were moved too.

## [0.4.6] — 2026-10-22
### Added
- **Context meter** next to the chat box: a ring with the percentage of the model's context window the conversation fills (the real count from llama.cpp after each answer, an estimate for what you are typing and attaching). Click it for the numbers, what happens when it fills up, and shortcuts to a new chat or Settings. `/api/generate` reports `context_tokens` and `context_size`.
### Changed
- Opening another chat while one is still answering keeps the answer going in its own tab, and it is saved to the right chat when it ends.
- Edit and copy buttons under your own messages use the same icons as the replies.
### Fixed
- Characters like "—", "è" or "…" could reach the chat broken (a replacement character) when a reply was cut between the bytes of one character.
- A data race in the download watchdog (the stall timeout was read by a goroutine that can outlive the download attempt), and a download test that failed on Windows when its state file was still being written during cleanup.
- Docs: BUILD, CONTRIBUTING and the pip README no longer point at 0.3.49 and describe the current release steps; the Windows installer script takes its file name and version from `PRODUCT_VERSION`.

## [0.4.5] — 2026-10-21
### Changed
- **Web search and thinking are on by default** in the chat, and Vortelio remembers your choice: turn either off and it stays off after a restart (and after visiting a studio, which used to switch thinking off).
- With a model that cannot call tools, web search is simply not used (the Tools menu says "This model can't search the web") instead of adding a notice to every answer.
- Thinking applies to models that have it in their chat template; other models are no longer asked to imitate it with `<think>` tags.

## [0.4.4] — 2026-10-21
### Added
- **Queue messages while the model answers**: press Enter during a reply and the message (with its attachments) waits above the box; queued messages are sent one after another as each answer ends. Each has *Send now* (stops the current answer and sends it), *Edit* (back into the box) and remove. After Stop the queue waits for you instead of sending. Every tab has its own queue.

## [0.4.3] — 2026-10-21
### Added
- **Documents in the chat**: attach a PDF, Word (.docx), PowerPoint (.pptx), Excel (.xlsx), OpenDocument, EPUB, RTF or HTML file and every model can read it — also without tools and in Assistant mode. The file is read as soon as you attach it (the chip shows "PDF · 12 pages"), and its text goes into the message within the model's context window (what does not fit is left out with a note). The agent's `read_file` reads these documents too. `/api/upload` returns the extracted text.
- **Cloud models** dialog, like Claude's connectors: every provider as a card (connected or not), paste a key and it is checked by listing the provider's models live, then choose which models appear in the model picker (the curated ones, with prices, on top). Replace or add backup keys, disconnect, or connect your own OpenAI/Anthropic-compatible server. Image, audio and video providers are in the same place. Reachable from the model menu ("Cloud models"), the Tools menu and My models.
### Changed
- Whether a model can use tools is read from its own chat template (the one llama.cpp runs), not guessed from its name: models like LFM2.5 are no longer told they "can't use tools". `/api/models` reports `tools` for chat models.
- The interface starts in English; Italian stays available in Settings.
- Settings: General (theme, language) → Chat (keep loaded, memory, context window) → Default models → Updates → Shortcuts → Advanced.
- First run: "Use a cloud assistant" opens the cloud models dialog.
- Error messages and notifications are translated when the interface is in Italian.

## [0.4.2] — 2026-10-21
### Added
- **Hugging Face browser** (Download models → Hugging Face), like LM Studio's Discover: trending models as soon as it opens, search with type/sort/size filters, "GGUF only" and "Fits my PC". Pick a model to see its **model card (README)** with images and links, its stats and licence, and every GGUF quantization with its real size (all parts of split files), whether it fits this computer and a one-click Download; the recommended quant is on top. Gated repositories and repositories without GGUF files say what to do. API: `GET /api/hf/model?id=owner/name`.
- Italian for the newer parts of the interface; the language follows the browser on first start.
### Changed
- Hugging Face answers are cached for 10 minutes (searching again or reopening a model is instant), the search asks Hugging Face for the selected type, and an empty search lists what is trending.
- A model downloaded from a file name is named by its quantization (`…:q4-k-m` instead of `…:qwen3-5-4b-q4-k-m-gguf`); readable names handle sizes like `0.8B`.
- Audio studio: Speak, Music and Sound effects use the same composer as the image and video studios.
- AI agents open in about 2 s instead of 6–20 s (one shared `npm list`, checks cached for a minute and run in parallel); agents show a lettered tile instead of an emoji.
- The chat model is no longer loaded when the app opens (only when you pick one, or with the first message), so opening Vortelio for the studios does not fill the memory.
### Fixed
- Loading another model could stop the one that was still answering, cutting the reply in half: the switch now waits for the answer to finish.
- Long inline code in replies and model cards no longer widens the page on phones.
- The status poll could raise "offline" errors in the browser console when the server was busy.

## [0.4.1] — 2026-10-21
### Changed
- **Tools menu** (was "+"): a single "Tools" button with switches, like Claude's "Search and tools". Assistant shows only Web search and Think first; Agent adds Files & calculator, Create media, Private chat, then *How the agent works* (Developer, Autonomous), Skills, Connectors (MCP), Add a cloud model and Run on GPU/CPU. The output-type list, the model shortcuts and the notes are gone from it. Active tools show as chips in both modes.
- **Image and video studios**: one composer card like the chat — prompt, then model, shape, length (video), a settings button for steps/guidance/seed and Generate on one row; readable model names (`FLUX 1 Schnell` instead of `city96--flux-1-schnell-gguf:q2-k`).
- **Tools page**: a side list grouped into Knowledge, Try models, Manage and Integrations instead of 11 tabs in a row.
- Agent permissions menu (Plan · Ask · Auto) with a one-line explanation each.
- **No more emoji** in buttons, menus, titles, dialogs, settings and notifications (only ✓ ✗ ✕ marks stay). Replies from models are untouched.
- `vortelio code`: `/model` lists models with readable names and a details line (this computer · quantization · size · tools) instead of emoji and raw file names; the header shows the folder as `~\…` and no longer repeats "(cloud)".

## [0.4.0] — 2026-10-21
### Added
- **The chat model stays ready** (like LM Studio): picking a local model loads it right away and it stays loaded for the whole conversation — no reload between messages. A dot on the model button shows its state (loading, ready, error) and the model menu has an **Eject** button. Settings → Chat → *Keep the model loaded*: until ejected (default), 1 hour, 30 or 5 minutes idle. Coming back to the chat after the image, video or audio studio (which borrow the GPU) reloads it in the background.
- API: `POST /api/models/load`, `POST /api/models/eject`, `GET /api/models/loaded`.
- Theme follows the system (new "System" option, now the default).
### Changed
- New model picker: search, readable names (`LFM2.5 8B A1B` instead of `Liquidai Lfm2 5 8b A1b Gguf (q8-0)`), a details line (parameters · quantization · size · tools), a "Loaded" badge, cloud models folded away with their price under the name.
- Chat restyled: no avatar, proper paragraphs instead of line breaks, quieter reasoning block, copy/regenerate icons and the stats (time · tokens · tok/s) on one discreet row under each reply.
- *My models*: grouped by type with readable names, a "Loaded"/"Default" badge, one main action (Chat, or open the studio) and a "⋯" menu for the rest; total disk use in the header.
- Settings icons, wording and a single Update button.
### Fixed
- From the second message on, the chat sent the history **without the new question**: the model answered with one empty token, and the next message got the answer to the previous one. The system prompt (and the personal info) was also dropped from the second message on.
- Two models could load at once (picking a model while another was still loading): the newer choice now cancels the older load.
- Every chat message without a keep-alive reset the model's lifetime to 5 minutes.
- "Use CPU" changed the detected hardware for all later requests.
- The shadow of the closed settings and side panels showed along the right edge of every page.

## [0.3.99] — 2026-10-21
### Changed
- **Download models** lists the same curated, tested image, audio and video models as the studio pages (Z-Image, SD 1.5, FLUX GGUF, Kokoro, DotTTS, Stable Audio, Parakeet, Whisper, Wan…) instead of an old hand-written list of Python models.
- Python models (Bark, CogVideoX, AnimateDiff, diffusers folders, TripoSR 3D) stay available from the command line as an advanced option; the GUI only offers models that run natively.
- CLI help examples use the native models (`image/z-image:turbo`, `audio/kokoro:82m`, `video/wan2.1:1.3b`).
### Removed
- The Python fallback for GGUF video models (it needed a `wan` package that does not exist): an unsupported video GGUF now says which models to install.
- Leftover stable-diffusion.cpp installer code from before the engine manager.

## [0.3.98] — 2026-10-21
### Added
- **Video studio** (sidebar → Video): describe a clip, pick a shape and a length, and generate it on your computer; Wan 2.2 can also start from a picture. Live step progress, results play in place, download, reuse the seed; clips are saved to the Downloads folder. Models install from the page in one click.
- Video runs natively on the same stable-diffusion.cpp server as the images (no Python): **Wan 2.1 1.3B** (recommended, runs on a 4 GB GPU: a 1-second clip takes about 5–10 minutes on a GTX 1650) and **Wan 2.2 5B** text/image-to-video (experimental on 4 GB: very slow). Downloading a model fetches its VAE and the UMT5 text encoder too.
- The engine writes MJPEG AVI: it is converted to H.264 MP4 when ffmpeg is installed, otherwise to an animated GIF.
- API: `GET /api/video/catalog`, `POST /api/video/generate` (server-sent progress, base64 result). The `generate_video` chat tool accepts `seconds`.
### Changed
- `video/wan:1.3b` and `video/wan:14b` (Python diffusers) are replaced by `video/wan2.1:1.3b` and `video/wan2.2:5b`.
### Fixed
- A video generated from the chat without ffmpeg was a GIF saved and labelled as MP4.

## [0.3.97] — 2026-10-20
### Added
- **Image studio** (sidebar → Images): describe a picture, pick a shape (square, portrait, landscape, wide) and generate one or more images; advanced settings for steps, guidance, seed and what to avoid. Results show in a gallery (click to enlarge, download, reuse the seed) and are saved to the Downloads folder. Models install from the page in one click.
- Image models run on a persistent stable-diffusion.cpp server (`sd-server`): the model loads once and stays ready for the next image, with live step progress; it stops after 5 minutes idle or when the chat needs the GPU.
- Model families: each knows the extra files it needs (VAE, CLIP-L, T5-XXL, Qwen3 text encoder) and the settings it was trained for (steps, guidance, sampler, size, negative prompt). Downloading a model fetches its extra files too, shared between models of the same family. This makes FLUX.1 and **Z-Image Turbo** work (new default: best quality, readable text, runs on a 4 GB GPU).
- API: `GET /api/image/catalog`, `POST /api/image/generate` (server-sent progress, base64 PNG results), `POST /api/image/unload`.
### Changed
- The `generate_image` chat tool and `/v1/images/generations` use the native engine with the model's own defaults; the tool accepts `width`, `height` and `negative_prompt`, the OpenAI endpoint honours `size` and generates `n` images in one batch. Without a model name the best installed image model is used.
- `image/openjourney` is now called `image/sd1.5` (the old name still works).
### Fixed
- Every image reloaded the model from disk and used Stable Diffusion 1.5 settings (CFG 7, 512×512, negative prompt) for every model; FLUX models could not run at all because their VAE and text encoders were never downloaded.
- `vortelio run` with an image or audio model no longer leaves the engine running after the command ends.

## [0.3.96] — 2026-10-20
### Added
- **Audio studio** (sidebar → Audio & music): Speak, Clone a voice, Edit speech, Music, Sound effects, Separate tracks and Transcribe, each with its own page. Recordings can be uploaded in any format or recorded from the microphone; results play in place and can be downloaded. Models install from the page in one click (Downloads panel).
- Native audio engines, no Python: audio.cpp for speech (Kokoro: 54 voices including Italian), voice cloning and speech editing (DotTTS-Edit, multilingual; VoxCPM), music and sound effects (Stable Audio 3 Small), stem separation (HT-Demucs: vocals, drums, bass, other) and transcription (Parakeet, 25 languages); whisper.cpp for Whisper models. One audio model is loaded at a time, the GPU is taken from the chat model only while it works, and an idle engine stops after 5 minutes.
- Curated audio catalog, all tested end to end on a 4 GB GPU. Any audio.cpp GGUF works too: its family, tasks, languages and voices are read from the file.
- API: `GET /api/audio/catalog`, `POST /api/audio/{speech,generate,edit,separate,transcribe}`. The chat assistant gains a `generate_music` tool, and `text_to_speech` accepts a voice.
### Changed
- `/v1/audio/speech`, `/v1/audio/transcriptions` and `/v1/audio/translations` run on the native engines and pick a model that can do the task (an OpenAI name such as `tts-1` or `whisper-1` falls back to the best installed one). OpenAI voice names map to the model's voices (`nova` → `af_nova`). `response_format` mp3/ogg/flac/opus/aac is honoured when ffmpeg is installed; otherwise WAV is returned with the right content type (it was labelled mp3).
- `audio/kokoro:latest` now installs the native Kokoro model.
### Fixed
- Model manifests saved with a UTF-8 BOM (e.g. edited in Notepad) made the model disappear.

## [0.3.95] — 2026-10-20
### Changed
- Local models are placed on the GPU by llama.cpp's own memory fitting (`--fit` / `llama-fit-params`), measured against the VRAM that is actually free, instead of a guess that assumed every model has 40 layers. The safety margin scales with the card (~8%, 256–1024 MiB) instead of llama.cpp's fixed 1 GiB, which on a 4 GB GPU cost a third of the layers. Measured on a GTX 1650 with qwen3.5:4b: 5.8 → 11–18 tok/s while another app shares the GPU, up to 28 tok/s with the card free.
- Default context 8192 tokens (was 4096). Native chat templates (`--jinja`) for every model.
- One model resident at a time: loading another model, or a different context size, first stops the previous one (`VORTELIO_MAX_LOADED_MODELS` raises the limit). Image, video, audio and 3D generation free the GPU from the chat model first; a chat that called such a tool reloads its model automatically and continues (`VORTELIO_GPU_SHARE=1` keeps everything resident).
- GGUF downloads fetch every shard of split quants and, for chat models, the vision projector (`mmproj`), which is then used automatically. Without a quant in the reference, Q4_K_M is picked.
- `/api/ps` reports the VRAM a model really uses.
### Fixed
- Think off was ignored by reasoning models (Qwen 3.5, GLM…): they kept thinking and, with a token limit, returned an empty answer. The switch now reaches the model's chat template.
- Embeddings (`/api/embed`, `/api/embeddings`, `/v1/embeddings`, RAG) returned `null` vectors: they now run on a dedicated embedding server with mean pooling.
- A model that once failed on the GPU (for example while another app held the VRAM) stayed on the CPU forever; it is now retried on the GPU.
- Two simultaneous requests for a model no longer start it twice; a crashed llama-server is detected and restarted.
- Long tool-call arguments (e.g. a whole file to write) could cut the response off silently (64 KB line limit).
- Ollama responses now carry real `eval_count`, `eval_duration`, `prompt_eval_count` and `load_duration`.
- GGUF inspection misread every key after a large vocabulary and was very slow.

## [0.3.94] — 2026-10-20
### Added
- Downloads panel (sidebar → Downloads): every model and engine download is a background job. It keeps going when the page is closed, resumes by itself after Vortelio restarts, and can be paused, resumed, retried or cleared. Shows size, speed and time left.
- Native engines (Downloads → Engines): stable-diffusion.cpp (images, video), audio.cpp (speech, music, voice editing and cloning) and whisper.cpp (speech to text) install as pinned prebuilt releases — no Python. Each install is checked against the release SHA-256, must start before it replaces the working one, and the previous version is kept for one-click restore. CUDA builds share one copy of the CUDA runtime (hard links), reusing llama.cpp's when present.
- Hugging Face token for gated models (Downloads → Engines, or `HF_TOKEN`).
- API: `GET /api/downloads`, `GET /api/downloads/events` (SSE), `POST /api/downloads/{start,cancel,retry,dismiss}`, `GET /api/engines`, `POST /api/engines/{install,rollback,remove}`, `GET/POST /api/hf/token`.
### Changed
- Model downloads are resumable: an interrupted transfer continues from where it stopped (HTTP Range) instead of starting over, dropped or stalled connections are retried automatically, and every file is checked against the size and SHA-256 published by Hugging Face before it is used. A truncated file is no longer mistaken for a complete one.
- `/api/pull` no longer cancels the download when the client disconnects; it follows the background job.
- Image generation uses the pinned stable-diffusion.cpp engine instead of the latest upstream build.
### Fixed
- Streaming responses (chat tokens, download progress) were held back in 4 KB chunks: the request logger hid `http.Flusher` from every handler.

## [0.3.93] — 2026-09-29
### Added
- Any OpenAI-compatible (`/v1/chat/completions`: LM Studio, vLLM, LocalAI, LiteLLM, llama.cpp, Ollama, another Vortelio…) or Anthropic-compatible (`/v1/messages`) endpoint can be added as a provider, with or without an API key. Custom providers are saved server-side (`~/.vortelio/cloud_providers.json`) and work everywhere: web UI, `vortelio code`, the menu TUI, the unified `/v1` gateway and agents.
- `vortelio code` `/model`: "＋ Add provider / API key" configures OpenAI, Anthropic, OpenRouter, Gemini, Groq, Mistral, xAI, DeepSeek, Together, Perplexity, Ollama Cloud or a custom endpoint without leaving the terminal (key input is masked). "＋ Browse all models of a provider" lists the provider's live catalog (`/v1/models`) with type-to-filter.
- Web UI: "Add cloud model" loads the provider's live model list; custom endpoints choose the API format (OpenAI / Anthropic).
- API: `POST/DELETE /api/cloud/custom`, `GET /api/cloud/models?provider=`.
### Changed
- `/model` in `vortelio code` now lists the models of every configured provider, including paid ones (OpenAI, Anthropic…), which previously showed nothing.
- Anthropic model list updated (Claude Opus 5.5, Sonnet 5.5, Fable 5.1, Haiku 4.5).

## [0.3.92] — 2026-09-29
### Changed
- Web UI, Agent → Developer: cleaner IDE-style workspace. The working folder is a compact pill in the composer instead of a full-width path bar, and it is remembered between sessions. The file explorer shows the folder name, line icons and expand arrows. Tool calls are one quiet row — status (spinner, check, cross), a readable action ("Read", "Run", "Edit"…) and its target (path, command, query) — expandable for arguments and result.
- Capability chips without emoji; notifications appear at the top instead of covering the composer; the duplicated "Mode: …" label is gone (the Plan/Ask/Auto menu stays).

## [0.3.91] — 2026-09-29
### Changed
- `vortelio code` `/model` lists only models usable on each provider's free plan: Gemini (3.8/3.5 Flash, 2.5 Pro/Flash/Flash-Lite), Groq (gpt-oss 120B/20B, Qwen3.8 27B), Mistral (Large, Medium, Small, Codestral), OpenRouter (free models, checked against the live catalog) and Ollama Cloud. Providers without a free plan list nothing.
- "＋ Custom model…" asks for the provider, then just the model id; custom models are remembered and work with every provider.
- `vortelio code` no longer streams the model's reasoning by default: only the "Thinking…" spinner shows. Ctrl+O or `/thinking on` reveals it; an explicit `show_thinking` setting is still honoured. (Version 0.3.90 was never released on its own; its changes ship in 0.3.91.)

## [0.3.89] — 2026-09-29
### Added
- `vortelio code` `/model`: "＋ Custom model…" entry; custom cloud models are remembered and shown again for providers with a key.
### Changed
- Ollama Cloud picker in `vortelio code` shows a short featured list instead of the full live catalog.

## [0.3.88] — 2026-09-28
### Added
- `vortelio code` rewritten in the style of Claude Code / Codex / OpenCode: permission modes (plan · ask · edits · auto, Shift+Tab), allow/deny rules, colored diffs in approvals, todo list, AGENTS.md/CLAUDE.md project memory with `/init` and `# note`, saved sessions (`/resume`, `-c`, `-r`), `/compact` (automatic when the context fills up), `/undo`, `/diff`, `/context`, `/status`, `/config`, `/permissions`, custom `/commands`, `!shell`, `@file`, Esc to interrupt, multi-line input, and a non-interactive `-p` mode with JSON output.
- Coding tools follow the usual conventions: numbered paged reads, unique exact-match edits (`replace_all`), read-before-edit, regex grep with include filter, real `**` globs, shell timeout and exit code.
- Ollama Cloud models are listed live from ollama.com (cheapest first, with prices); updated offline list.
- Web UI approvals show a colored diff for file edits.
### Fixed
- Reasoning of thinking models (Qwen 3.5, Gemma 4, gpt-oss, DeepSeek…) was never shown: llama.cpp and cloud providers send it in a separate field that was dropped. It now streams in the web UI, `vortelio run` and `vortelio code`.
- Local answers were cut at 512 tokens (reasoning models often returned nothing) and streams longer than 2 minutes were aborted.
- Plan and ask modes were bypassed: builtin file tools shadowed the approval-gated coding tools.
- `vortelio code` sent no system prompt to local models, used a 4K context and truncated every tool result to 2,000 characters.
- `--flash-attn` was passed to llama-server without its value.

## [0.3.87] — 2026-09-28
### Fixed
- Windows: updating from the web GUI or `vortelio update` did nothing. The updater was killed together with uv's launcher job when Vortelio exited; it now starts outside that job and completes.
### Added
- Auto-update (off by default): Settings → Updates → Auto-update, or `vortelio update --auto on|off`. The server installs new versions when idle and restarts itself.

## [0.3.86] — 2026-09-28
### Changed
- Model catalog refreshed: Qwen 3.5 (0.8B/4B/9B), Qwen 3.8 27B, Qwen 3.6 35B-A3B, Qwen3 Coder 30B, Gemma 4 (E2B/E4B/12B/26B), gpt-oss 20B. Older models stay installable by name.
- Onboarding recommends `qwen3.5:4b`; Gemma 4 recognised as tool-capable.

## [0.3.85] — 2026-09-28
### Changed
- New UI: calmer, minimal look — SVG icons, indigo accent, fewer controls on screen, simpler model catalog.
### Added
- llama.cpp is installed automatically on first use and kept up to date (at startup, and when a model needs a newer engine). Settings shows the engine build with a one-click update.
### Fixed
- Chat stayed silent when llama.cpp was missing.
- llama.cpp download on macOS/Linux (upstream switched to `.tar.gz`, shared-library symlinks).

## [0.3.84] — 2026-09-28
### Fixed
- Linux/macOS builds failed (`shellQuote` undefined), so no release was published after v0.3.76 and `vortelio` returned HTTP 404 on first run. Releases are now published automatically when the version changes.

## 0.3.50 – 0.3.83
No detailed notes for these versions. Highlights:
### Added
- Python wrapper package (`vortelio-pip/`) — install via `uv tool install vortelio` or `pip install vortelio`
- Cross-platform launcher: bundles binary in wheel, downloads from GitHub Releases on miss
- GitHub Actions CI + release workflow
- Issue / PR templates, CONTRIBUTING, CODE_OF_CONDUCT, SECURITY

## [0.3.49] — 2026-04-11
### Fixed
- Auth overlay invisible: missing `position:fixed` CSS — Account button appeared dead
- `authShowOverlay()` resets form, focuses email
- `authApplySession()` shows overlay correctly after logout

## [0.3.47] — 2026-04-10
### Fixed
- Code on single line: AI text nodes switched from `<span>` to `<div>` to preserve `white-space:pre`
- Account dropdown menu HTML was never inserted in DOM
### Added
- Full README with file structure, build instructions, API routes, data paths

## [0.3.46] — 2026-04-10
### Added
- Account dropdown: Settings, Change password, Sign out
### Fixed
- Kokoro TTS on Python 3.14: `kokoro-onnx` primary backend (no `espeak-ng`), `kokoro` fallback for ≤3.12
- Code block CSS: dark bg, full width, copy button top-right

## [0.3.45] — 2026-04-09
### Fixed
- Topbar layout: Settings/Save left, Account right — no overlap
- Ollama Cloud latency: direct fetch to `ollama.com`, no Go proxy buffering
- Audio SyntaxError: `buildWhisperScript` rewritten as string list

## [0.3.44] — 2026-04-09
### Fixed
- GUI disconnected: `init()` called before `#auth-overlay` in DOM → silent crash → polling never started. Wrapped in `DOMContentLoaded`
- Hardware detection cached with `sync.Once` (was running `nvidia-smi` per `/api/status`)
- `service_windows.go` looked for `pullai-server.exe` instead of `vortelio-server.exe`

## [0.3.43] — 2026-04-09
### Fixed
- GUI red dot: `/api/status` timeout raised to 8s, retry every 2s

## [0.3.42] — 2026-04-08
### Fixed
- `DetectHardware()` cached, warmed up in background at server start
- Edge/Chrome profile dir moved to `~/.vortelio/app-profile`

## [0.3.41] — 2026-04-07
### Fixed
- Server exe lookup: `vortelio-server.exe` → `pullai-server.exe` → self (back-compat)
- Removed last `pullai` strings from CLI error messages

## [0.3.40] — 2026-04-06
### Fixed
- Ollama Cloud 401: endpoint fixed `/api/chat` → `/v1/chat/completions`
- Cloud model list cleanup, removed non-existent `qwen3-vl-235b-cloud`
- IT↔EN translations completed for cloud / agents / auth panels
- GUI polling every 2s instead of waiting 15s

## [0.3.39] — 2026-04-05
### Fixed
- Audio on Python 3.14: `faster-whisper` primary backend (no ctypes crash)
- Installer: `/oname=vortelio.exe` rename works
### Added
- Gemini API: `streamGenerateContent?alt=sse`, header `x-goog-api-key`

## [0.3.38] — 2026-03-30
### Added
- Rename Votelio → Vortelio across codebase
- Cloud API panel: 8 providers (Ollama, OpenAI, Anthropic, Gemini, Groq, Mistral, OpenRouter)
- AI agents: OpenClaw, Open Code with install/start/stop/web UI
- Auth: email+password (SHA-256+salt), Google OAuth, session in localStorage
- Code block rendering during streaming with dark theme + copy button
### Fixed
- NSIS installer: `/oname=` to rename exe during install

[0.4.7]: https://github.com/metiutek/Vortelio/releases/tag/v0.4.7
[0.4.6]: https://github.com/metiutek/Vortelio/releases/tag/v0.4.6
[0.4.5]: https://github.com/metiutek/Vortelio/releases/tag/v0.4.5
[0.4.4]: https://github.com/metiutek/Vortelio/releases/tag/v0.4.4
[0.4.3]: https://github.com/metiutek/Vortelio/releases/tag/v0.4.3
[0.4.2]: https://github.com/metiutek/Vortelio/releases/tag/v0.4.2
[0.4.1]: https://github.com/metiutek/Vortelio/releases/tag/v0.4.1
[0.4.0]: https://github.com/metiutek/Vortelio/releases/tag/v0.4.0
[0.3.99]: https://github.com/metiutek/Vortelio/releases/tag/v0.3.99
[0.3.98]: https://github.com/metiutek/Vortelio/releases/tag/v0.3.98
[0.3.97]: https://github.com/metiutek/Vortelio/releases/tag/v0.3.97
[0.3.96]: https://github.com/metiutek/Vortelio/releases/tag/v0.3.96
[0.3.95]: https://github.com/metiutek/Vortelio/releases/tag/v0.3.95
[0.3.94]: https://github.com/metiutek/Vortelio/releases/tag/v0.3.94
[0.3.93]: https://github.com/metiutek/Vortelio/releases/tag/v0.3.93
[0.3.92]: https://github.com/metiutek/Vortelio/releases/tag/v0.3.92
[0.3.91]: https://github.com/metiutek/Vortelio/releases/tag/v0.3.91
[0.3.89]: https://github.com/metiutek/Vortelio/releases/tag/v0.3.89
[0.3.88]: https://github.com/metiutek/Vortelio/releases/tag/v0.3.88
[0.3.87]: https://github.com/metiutek/Vortelio/releases/tag/v0.3.87
[0.3.86]: https://github.com/metiutek/Vortelio/releases/tag/v0.3.86
[0.3.85]: https://github.com/metiutek/Vortelio/releases/tag/v0.3.85
[0.3.84]: https://github.com/metiutek/Vortelio/releases/tag/v0.3.84
[0.3.49]: https://github.com/metiutek/Vortelio/releases/tag/v0.3.49
