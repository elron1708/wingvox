Wingvox – Step by step

**Quick start**

1. **AI:** click “Sign in for free” and sign in on the web page. You do not need to copy a key.
2. **Game:** start Galaxy Unwritten and load your save. Wingvox notices by itself.
3. **Companions:** invite one or more in the game under “AI companions”. Wingvox finds the names.
4. **Take off:** click the button or wait 45 seconds. From then on Wingvox connects by itself whenever the game runs.

If something does not work, click “Something not working?”. The details below describe the classic window and all services.


Step 1: Download Wingvox and start it
1. Download Wingvox and double-click Wingvox.exe.
2. The Wingvox window opens – no installation and no browser needed.
3. At the top you see the guided start with four steps. Below are the controls, the log and the footer with the Info button (all legal notices are there).
Important: Wingvox is an unofficial hobby project and is not affiliated with the game developer or the AI providers. You use your own key and your own account at your own risk.

Step 2: Choose a provider (the free recommendation comes first)
1. Choose your AI provider from the list. The recommended providers are at the top: OpenRouter (free models only) and Google Gemini (AI Studio). Further providers follow, with Custom endpoint at the very bottom.
2. Do you not want an account or key? Choose Local mode (see step 6).
3. OpenRouter offers free models with a daily limit of about 50 requests per day. After a one-time payment of 10 US dollars in credit the limit rises to about 1,000 requests per day. For OpenRouter, Wingvox automatically selects only free models – no token costs are incurred. The window shows which free model is active and how many requests you have used today.
4. Google Gemini (AI Studio): In the EU (EEA/UK), Google only allows the Gemini API for this kind of program with a project that has billing enabled – the free tier may be restricted here. Whether and how much Gemini costs depends on your Google project and current terms. Wingvox cannot promise permanently free use of Gemini.

Step 3: Enter your own key
1. Paste your API key into the field (the field hides it).
2. Do you not have one yet? Click “I don't have an account yet” – Wingvox shows a short guide and opens the provider's official page.
Note: Providers can change their free offers and limits at any time. The provider's terms always apply. Only use official pages and never share your key.

Help if you do not have an account yet:
• OpenRouter (recommended, free models only):
  1. Open https://openrouter.ai in your browser.
  2. Click Sign in at the top right and create an account (e.g. with Google or email).
  3. Click your profile at the top right and then Keys (direct: https://openrouter.ai/keys).
  4. Click Create Key, enter a name (e.g. “Wingvox”) and create the key.
  5. Copy the key immediately (it is shown only once) and paste it into Wingvox.
• OpenCode (account and free models):
  1. Open https://opencode.ai in your browser.
  2. Click Sign up and create an account.
  3. Confirm your email or follow the sign-in steps.
  4. Free models (e.g. Big Pickle) are available in the OpenCode app; they can change. In Wingvox, enter your key from the Console for the OpenCode Zen provider (credit required) – or use OpenRouter or Local mode for free models.
  Tip: The OpenCode provider in Wingvox is intended for OpenCode Zen (credit) and OpenCode Go (subscription). The free models of the OpenCode app do not run through this API key.
• DeepSeek (very inexpensive):
  1. Open https://platform.deepseek.com in your browser.
  2. Create an account and sign in.
  3. Add some credit under Top up (even small amounts last a long time).
  4. Go to API keys (https://platform.deepseek.com/api_keys) and click Create new API key.
  5. Important: The key is shown only once. Copy it immediately and store it safely (e.g. in a password manager). Then paste it into Wingvox.
  6. DeepSeek is paid but very cheap; repeated text becomes cheaper automatically (prefix caching).
• Google AI Studio (Gemini):
  1. Open https://aistudio.google.com in your browser and sign in with a Google account.
  2. Click Get API key (or https://aistudio.google.com/app/apikey) and create a key.
  3. Copy the key and paste it into Wingvox for Google Gemini (AI Studio).
  4. EU note: In the EU (EEA/UK), Google only allows the Gemini API for this kind of program with a project that has billing enabled – the free tier may be restricted. On the free tier Google may use inputs to improve its products.
  5. Whether and how much Gemini costs depends on your Google project and current terms. Wingvox cannot promise permanently free use of Gemini.

Step 4: “Test connection”
1. Click “Test connection”. Wingvox checks your key and the connection to the game.
2. If it says “Everything ready”, you are good to go.
If something does not work: every message in Wingvox also tells you what you can do now.
• Wrong key: Check that you pasted the complete key without spaces and that it belongs to the selected provider. If necessary, create a new key at the provider.
• Game not found: Under “More settings” click “Choose game folder …” and select the Galaxy Unwritten folder (it contains the game EXE or the .mcpb file).
• Ollama is not running: In Local mode click “Set up local” again. Check that enough disk space is free and that an antivirus program is not blocking the start. Then “Test connection”.

Step 5: Enter companion name and start
1. Enter exactly the name you created in the game under “AI companions” (e.g. “Nova”).
2. Click “Start now” (or Start at the top).
3. Start: the companion takes its place in the game and listens. The log shows what happens.
4. Stop: click Stop when you want to finish. The companion is disconnected cleanly.
5. “Show/hide first steps” lets you reopen or collapse the guided start later.
If the companion sleeps or does not react: type continue in the game and press Stop in Wingvox, then Start again. Check that the name is spelled exactly as in the game.
Checklist before starting:
• The companion is created in the game under “AI companions” and has the role Helper.
• Under Speaks up select Only when asked (not “Always”) so the companion does not interrupt unasked and waste tokens.
• BRAIN warning: BRAIN autonomy with a local model is weaker than with cloud models – choose a cloud model for independent tasks or keep the task small.
• Auto-disconnect during long idle periods is enabled in the game (or press Stop manually during breaks) so that no unnecessary requests run.
• Budget slider misconception clarified: the budget slider in the game only limits game credits, not your AI provider's tokens. Your API costs are shown at the provider.

Step 6: Local mode (optional) – Guide to your local AI
In local mode the AI runs entirely on your own PC – no account, no key, no cloud. Wingvox uses its own Ollama instance on 127.0.0.1:11435; you do not need to enter anything in another Ollama app.

How it works (one-click setup):
1. In step 1 select the provider Local (Ollama).
2. Click the large button “Set up local AI (free, no account)” (in the assistant and in the settings).
3. Confirm the download with the displayed size. Wingvox checks or starts its own Ollama instance, downloads the recommended model (progress bar in the window) and runs a quick connection test.
4. Wingvox then shows “Local AI is set up”. You can click “Test connection” and “Start now” as usual.
5. You can pick Qwen3 8B in the model list, but it is rarely worth it: next to the game it needs at least 20 GB of video memory and it is slower.
Important: the first download is about 1.9 GB (Qwen3.5 2B), 3.4 GB (Qwen3.5 4B), or 6.6 GB (Qwen3.5 9B). You need internet and free disk space. After that everything runs offline.

Model recommendation by video memory:
• 20 GB of video memory or more: Qwen3.5 4B, balanced mode (GPU).
• less video memory but at least 24 GB of RAM: Qwen3.5 4B, quiet mode (CPU, 0 MB VRAM).
• otherwise or unknown: Qwen3.5 2B (about 1.9 GB, Vision + Tools), quiet mode (CPU, 0 MB VRAM).
Why? Galaxy Unwritten already uses nearly 12 GB of VRAM while flying. Running Qwen3.5 2B on CPU (“quiet”) uses 0 MB VRAM – keeping 100% of your graphics card for the game while Vision (looking at the screen) and Tools still work.

Spare the graphics card (under “More settings”):
• balanced: the model also uses the graphics card, answers are faster (20 GB+ VRAM).
• quiet (CPU): the model runs only on the processor (0 MB VRAM), leaving the graphics card completely free for the game (recommended up to 12 GB VRAM).

Automatic optimisations: Wingvox tunes the local model automatically, fine-tuned for the game (short answers, low memory use, unloads the model after 30 minutes of inactivity and immediately when you press Stop).

Honest limits: Local mode is practical and free, but weaker than a cloud model for BRAIN autonomy. For game questions and simple commands the small model is sufficient; complex multi-step tasks are better solved by cloud models.

Optional tip for quiet graphics cards: if your graphics card gets loud under load, you can lower its power limit (open a terminal as administrator): nvidia-smi -pl <watts>. This requires admin rights, lowers consumption by about 15–25 % with only 1–3 % speed loss. Which wattage your card allows is shown by nvidia-smi -q -d POWER.

Step 7: Provider comparison and tips
| Provider | Cost / quota | Strengths | Keep in mind |
| --- | --- | --- | --- |
| OpenRouter (free models only) | about 50 requests/day free; after 10 USD credit about 1,000/day | many models, easiest start | Wingvox filters to free models; watch the daily display in the window |
| Google Gemini (AI Studio) | free tier in the EU/EEA often only with a billing project | fast, good for longer texts | quota and prices depend on your Google project; no permanent free use promised |
| OpenCode Zen | credit required; free models only in the OpenCode app | many models via one account | key from the OpenCode console |
| OpenCode Go | included in the subscription | fixed monthly cost, large quota | usage subject to the subscription limits |
| OpenAI | paid per token | very high quality | no free quota |
| Anthropic Claude | paid per token | good text and tool calls | no free quota |
| Groq | generous free tier with rate limits | very fast answers | limits per minute/day; on 429 wait briefly |
| Cerebras | free tier with rate limits | extremely fast inference | quota can change at short notice |
| Mistral | free tier with rate limits | European provider | check limits per minute/month |
| xAI Grok | paid per token | fast answers | credit required in your account |
| Hugging Face | free tier with a small monthly quota | many open models | monthly limit |
| DeepSeek | paid, very inexpensive | good value for money | repeated text becomes cheaper automatically; key shown only once |
| Local (Ollama) | 0 EUR, only electricity | offline, private, no account, unlimited | needs about 2.5–5.2 GB disk space and is weaker on complex tasks |
| Custom endpoint | depends on your own endpoint | full freedom | enter base URL, model and key yourself |

Recommendation: you can play longest with local AI (unlimited, 0 EUR). Free in the cloud: OpenRouter with a second free provider as backup (e.g. Gemini or Groq). If you do not want to wait at all, use an inexpensive paid provider such as DeepSeek.
Tips to save quota:
• Leave “View screen” (look) off if you do not need it – this saves requests and tokens.
• In the game under Speaks up choose “Only when asked” so the companion does not talk unasked.
• On 429/rate limit wait briefly, switch model or top up credit.
• The budget slider in the game only limits game credits, not your AI provider's tokens.
• Only use official provider pages and never expose your key publicly. The key is stored only in your config.json and never in the log file.

Step 8: Log file – what Wingvox is doing
Here you can always look up what Wingvox is doing. Every entry is also written with a timestamp to wingvox-protokoll.txt next to Wingvox (without API keys). At 1 MB the file is rotated: the old one becomes wingvox-protokoll.alt. The “Open log file” button shows the file. Typical entries are “Connection to game established”, “Request sent to provider … (model …)”, “Response received”, the say action in the game and used tools.

Step 9: Test companion (without starting the game)
In the main window there is a small input field “Test companion” and a button. Type a question and press Enter or the button. Wingvox sends it with a short fixed system prompt (same role as in game operation), but without tools (no look), without a game connection and without a say action. With cloud providers you see answer, duration and approximate tokens/cost; in local mode only the duration. Questions count towards the daily counter.

Step 10: Start automatically
Under “More settings” there is the option “Start automatically when Galaxy Unwritten starts”. Wingvox checks every few seconds whether the game is running, connects automatically and disconnects when the game ends. The status then shows “Automatically connected”; after the game ends Wingvox waits for the next game start. If the option is off, nothing happens.

Step 11: Not working? Check here
The button “Not working? Check here” runs checks in order: Game found?, Key valid? (mini test request), Model/provider reachable?, Local AI running (if local mode)? and Connection to game? Wingvox repairs small problems itself (restart Ollama instance, rebuild connection). At the end it says “Everything ready.” or clearly names the missing step.

New in version 1.1.0:
• Language: top right switches immediately between Deutsch and English. The choice is saved.
• Update notice: if a newer version is available on GitHub, a clear banner appears at the top with “Open download”.
• Plain-language errors: wrong key, rate limit, no internet connection and empty credit are explained clearly.
• OpenRouter daily limit: from 40 requests per day the window shows the remaining free requests; at 50 a notice with a link to top up credit appears.
• Notification area (tray): the X asks once whether Wingvox should minimize to the notification area or exit. The tray icon gives you Open, Start, Stop and Exit.
• Local AI in one click: the button “Set up local AI (free, no account)” confirms the download size, sets everything up and then shows “Local AI is set up” including a model switch to the stronger 8B model with a clear warning.
• Log file: every entry is also written to wingvox-protokoll.txt (without keys, rotated at 1 MB to wingvox-protokoll.alt); “Open log file” shows it.
• Test companion: small input field in the main window tests the provider without the game; questions count towards the daily counter.
• Not working? Check here: automatic checks in order with repair of small problems and a clear statement of what is missing.
• Start automatically: under “More settings” Wingvox starts the companion automatically as soon as the game is running and disconnects when the game ends.
• Startup log: `%LOCALAPPDATA%\WingVox\startup.log` records startup; errors also go to `wingvox-fehler.txt`; `-diagnose` adds detailed steps and a visible error dialog reports startup failures.

---

## New: NVIDIA NIM, Qwen 3.5 2B & Comfort Features

- **NVIDIA NIM (free, no daily limit):** Available right in Setup and **Settings → AI provider & key** (~40 requests/minute, no credit card required; free key from `https://build.nvidia.com/`). On `404` model errors, Wingvox automatically falls back to the next model in the list.
- **Qwen 3.5 2B (local, extra light):** In Local mode (Ollama), **Qwen3.5 2B** (~1.9 GB, with tools & vision) runs smoothly alongside the game.
- **Automatic local fallback & Extra frugal:** In **Settings → Game & behavior**, enable **Automatically switch to local AI on daily limit**, **Extra frugal**, **Connect automatically**, or **Dark theme (Dark Mode)**.
- **Crew & Activity filters:** All 8 companion slots (`01–08`) are editable directly in **Crew** (including **Paste from game invitation**), and **Activity** supports filtering by message type/companion plus **Auto-scroll**.

