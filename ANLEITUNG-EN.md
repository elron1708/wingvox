Wingvox – Step by step

**Quick start**

1. **AI:** choose between “AI on this PC” (no account needed, see section 4) and “Service on the internet” (needs your own account, with the limits of the provider). Wingvox recommends one of the two to match your graphics card and tells you why. You can change it at any time under “AI”. It also shows what your graphics card can handle, and the limit and rules of each service.
2. **Game:** click “Start game” or start Galaxy Unwritten through Steam as usual, then load your save. Wingvox notices by itself.
3. **Companions:** invite one or more in the game under “AI companions”. Wingvox finds the names.
4. **Take off:** click the button or wait 45 seconds. From then on Wingvox connects by itself whenever the game runs.

If something does not work, click “Something not working?”.

Who is Wingvox for? For players who can set up an AI service themselves. You decide which AI you use, Wingvox only tells you whether your graphics card is enough for the AI on your PC, and recommends no particular service. The list only contains services where we found no rule against private use in a game (as of December 2026, no guarantee). You can enter anything else yourself at your own risk.

Important: Wingvox is an unofficial hobby project and is not affiliated with the game developer or the AI providers. You use your own key and your own account at your own risk. All product, company and brand names mentioned belong to their respective owners and are used for description only.

Data and costs: if you use an AI service on the internet, your radio messages, game data and, when the crew looks at it, pictures of the game screen go to that service. Paid services bill your own account. Wingvox names no prices, you find them on the provider’s website. With the AI on your PC the conversations with helper and companions stay there, as long as no service on the internet steps in as a backup (see the privacy notice). The crew may look at the game screen by default; you can switch this off under Settings, “Crew may look at the screen”. Details are under Settings, “Show privacy notice”.

1. Choosing an AI service
1. On first start the bridge guides you: “AI on this PC” starts the download at once if it fits your graphics card, “Start game” opens the game through Steam. Later, open “AI”: two cards, “Crew” and “Storyteller”, show what each one thinks with. Click “Change” to pick something else. For the crew you find “On your own PC” (no account, see section 4), “Sign in with OpenRouter” (age 18 and over) and the other services.
2. All other services are at the bottom of the page under “Advanced”: open the web page, copy the key and click “Paste copied key”. For Cloudflare Workers AI (10,000 neurons per day free) enter ACCOUNT_ID:API_TOKEN as the key.
3. OpenRouter offers free models with a daily limit of about 50 requests per day. With credit in your account the limit is higher. Wingvox asks OpenRouter for your real limit by itself. With “OpenRouter (free models only)”, Wingvox only selects models that OpenRouter reports with a price of 0. OpenRouter decides what applies and what is billed. Paid models: choose the service “OpenRouter (paid models)”. The same key works, usage is billed to your OpenRouter credit. The window shows which free model is active and how many requests you have used today.
4. LiteRouter is one of the services for the storyteller when your crew runs on your PC: under “AI”, click “Change” on the “Storyteller” card, then “Show services” and, at LiteRouter, “Set up now”. Open the web page, create a free account, copy a key under “API Keys” and paste it. Your texts may be used to train AI, so do not enter anything personal. Every player needs their own account.
5. Any other service: open Settings, “Add your own AI”, and enter the address, model and key from your provider’s website. The model has to be able to use tools. You use services you enter yourself at your own risk; Wingvox does not check them.

2. Getting your own key
Free services are heavily limited: depending on the service, you may have to stop after a short time until the limit resets. To play longer you need credit with the service or the AI on your own PC.

Note: Providers can change their free offers and limits at any time. The provider's terms always apply. Only use official pages and never share your key.

• OpenRouter (free models only):
  1. Open https://openrouter.ai in your browser.
  2. Click Sign in at the top right and create an account (e.g. with Google or email).
  3. Click your profile at the top right and then Keys (direct: https://openrouter.ai/keys).
  4. Click Create Key, enter a name (e.g. “Wingvox”) and create the key.
  5. Copy the key immediately (it is shown only once) and paste it into Wingvox.
• ChatGPT plan (Plus or Pro only):
  1. In Wingvox open AI and click “Continue with ChatGPT” at “With a ChatGPT plan”.
  2. Read the notes and tick the box.
  3. Sign in at OpenAI in your browser and allow Wingvox to use your plan. Done, you need no key.
  4. Important: every request counts towards your plan limit, also when the crew speaks by itself. Extra credits at ChatGPT may be used as well. You find usage and a separate limit for Wingvox in your ChatGPT settings under Usage. You can sign out at any time under AI. Wingvox is unofficial and not supported by OpenAI.
• DeepSeek:
  1. Open https://platform.deepseek.com in your browser.
  2. Create an account and sign in.
  3. Add some credit under Top up.
  4. Go to API keys (https://platform.deepseek.com/api_keys) and click Create new API key.
  5. Important: The key is shown only once. Copy it immediately and store it safely (e.g. in a password manager). Then paste it into Wingvox.
  6. DeepSeek is paid. See the provider’s website for the cost. Wingvox shows the cheaper times with the DeepSeek service (as of December 2026, without guarantee).

3. In the game
If the companion sleeps or does not react: type continue in the game, click “Disconnect crew” in Wingvox and then “Connect crew”. Check that the name is spelled exactly as in the game.
Game not found: under “Settings” enter the Galaxy Unwritten folder at “Game folder” (it contains the game EXE or the .mcpb file).
Wrong key: check that you pasted the complete key without spaces and that it belongs to the selected service. If necessary, create a new key.
Windows says “WebView2 Runtime” is missing: this is a free component from Microsoft that Wingvox needs to show its window. Click Yes, open the downloaded file and restart Wingvox.
Checklist before starting:
• The companion is created in the game under “AI companions” and has the role Helper.
• Under Speaks up select Only when asked (not “Always”) so the companion does not interrupt unasked and waste tokens.
• BRAIN warning: BRAIN autonomy with a local model is weaker than with cloud models – choose a cloud model for independent tasks or keep the task small.
• Auto-disconnect during long idle periods is enabled in the game (or click “Disconnect crew” during breaks) so that no unnecessary requests run.
• Budget slider misconception clarified: the budget slider in the game only limits game credits, not your AI provider's tokens. Your API costs are shown at the provider.

4. Local mode (optional) – Guide to your local AI
In local mode helper and companions run on your own PC – no account, no key, no cloud. The storyteller works with it too: characters answer you and offer you single missions with places and enemies from your save. For long stories you can give it a larger model, on a powerful PC or through a service on the internet. If you choose a service, your conversations with the characters and game data go there, even if your crew runs locally. Wingvox uses its own Ollama instance on 127.0.0.1:11435; you do not need to enter anything in another Ollama app.

How it works (one-click setup):
1. Close the game. On first start, click “AI on this PC” on the bridge. If it fits your graphics card, the download starts at once.
2. Otherwise open “AI” and click “Download” at “On your own PC”. If you already use another AI, first click “Change” on the “Crew” card. Wingvox downloads Ollama and the model that fits your graphics card and shows the progress.
3. Afterwards it says “In use”. “Check now” tests whether everything works.
4. The storyteller uses the same AI and hands out simple missions. If you want long stories, click “Change” on the “Storyteller” card and give it a larger model or a service on the internet.
5. The game and the AI share the graphics card. From 8 GB of video memory the AI runs on the graphics card, below that on the processor.
Important: the first download is 2.5 to 6.2 GB depending on the model. You need internet and free disk space. After that helper and companions can run without internet.
Everything in one folder: Ollama and the models live next to Wingvox in the KI folder. If you already have a local AI, Wingvox copies it there on first connect, which can take a few minutes.

Models by video memory:
• 16 GB or more: Nemotron 3.5 Bolt (about 6.2 GB) or Nemotron 3.5 Bolt small (about 3.4 GB).
• 8 to 16 GB: Nemotron 3.5 Bolt small (about 3.4 GB) on the graphics card; the game may stutter.
• Under 8 GB or no suitable card: Nemotron 3.5 Bolt small (about 3.4 GB) on the processor, very slow.
On the processor an answer can take minutes. A service on the internet is the playable alternative then.
These models run crew and storyteller together. For longer stories there is a larger one for big cards, which then also does both. Download it under AI, “Storyteller” card, “Change”, at “Its own large model on your PC”:
• 24 GB: Gemma 4 12B (about 7 GB).
• From about 32 GB: Nemotron 3.5 Lightning 30B (about 19 GB).

Qwen4 35B (about 24 GB, best with 32 GB of RAM or more) can be downloaded under “For advanced users”. It understands you best and decides for itself. The parts it needs often stay on the graphics card, the rest in RAM. When connecting, Wingvox measures the free space and adjusts the model to it, so start the game and load your save first. The first answer after connecting takes longer because the AI is reading in, on weaker PCs even a few minutes. After that it is usually faster. On weaker PCs later answers also take longer. On AMD cards it runs through Vulkan and is slower; this has not been checked on a real AMD card yet. If only little RAM is free alongside the game, Qwen4 reads part of the model from the SSD. This needs an extra program (llama.cpp, about 0.4 GB, NVIDIA cards only). Wingvox tells you and only downloads it if you agree. If there is not enough RAM even for that, Nemotron takes over for that session.
Both have not been tested on real graphics cards of this size yet (as of 1 January 2027).
Find the best model: under AI, “Advanced”, the button “Find the best model” gives every downloaded model the same 15 radio tasks, measures accuracy and speed on your PC and selects the best one.

Use your own model: if you downloaded a model into Wingvox's Ollama yourself, it is listed under AI, “Advanced”, at “Model”, marked “(downloaded by you)”. Wingvox has not tested such models.

Memory in the talk: also under “Advanced” you set how much the local AI remembers in a conversation (context size). The default is Automatic. More needs more graphics memory. If the game stutters afterwards, set it back.

Spare the graphics card (under AI, “Advanced”, “Runs on”):
• Graphics card: fast answers.
• Processor, very slow: only a last resort.
If the game has already filled the graphics card, Wingvox warns before it loads the AI. A service on the internet, which needs no video memory, or lower textures in the game will help.

Automatic optimisations: Wingvox tunes the local model automatically, fine-tuned for the game (short answers, low memory use, unloads the model after 30 minutes of inactivity and immediately when you disconnect the crew).

Honest limits: Local mode is practical and costs only electricity, but weaker than a cloud model for BRAIN autonomy. For game questions and simple commands the small model is sufficient; complex multi-step tasks are better solved by cloud models.

Optional tip for quiet graphics cards: if your graphics card gets loud under load, you can lower its power limit (open a terminal as administrator): nvidia-smi -pl <watts>. This requires admin rights, lowers consumption and costs some speed. Which wattage your card allows is shown by nvidia-smi -q -d POWER.

Speak freely, storyteller and learning (local AI):
• Speak freely: you do not need fixed voice commands. Just say what you mean in the game – the AI first works out what you intend and then gives the order. Wingvox tries to recognise whether you give an order, ask a question or say thanks.
• Answers from real data: the crew names mission target and time left, market prices and the state of every ship, and looks things up in the game's help texts. If Wingvox does not know a question, the AI gets an overview of all ships, cargo space, money and surroundings. If it is not sure about a sentence, it asks. It sometimes misunderstands idioms. AI can be wrong: answers, tips and orders of the crew may be incorrect.
• The storyteller talks back: characters in the game answer your radio calls in short, complete sentences. Turn on “Bring the storyteller” under Crew for this. With your crew’s AI you get simple missions and short stories of up to five missions. A mission only starts when you choose “Accept” in the game. When one is done, the next may come right away. Long stories need a larger model (under “AI”). If you use a service on the internet for this, the conversations with the characters go there, even with local AI.
• Calmer radio: how often the crew speaks up is decided by the game alone (its Speaks up setting).
• Learns from your corrections: say “No, they should trade” and Wingvox remembers what you meant by the sentence before, even after a restart. It is kept only on your PC in gelernt.json. “Forget what you learned” deletes it.

5. Provider comparison and tips
| Provider | Cost / quota | Strengths | Keep in mind |
| --- | --- | --- | --- |
| OpenRouter (free models only) | about 50 requests/day free; more with credit | many models, sign-in with one click | Wingvox filters to free models; watch the daily display in the window |
| LiteRouter (free models only) | up to 200 requests/hour according to the provider, plus a daily limit per model | many free models | 7 second pause per request; texts may be used for training |
| Cloudflare Workers AI | 10,000 neurons/day free | allowance restarts daily | some models require a payment method; key field: ACCOUNT_ID:API_TOKEN |
| Cerebras | trial credit only, payment method needed | fast answers | paid afterwards |
| Hugging Face | credit or PRO subscription needed | many open models | free accounts get no credit |
| ChatGPT plan | paid plan (Plus or Pro) | sign-in without a key | counts towards your plan limit |
| DeepSeek | paid, see the provider’s website | fast answers | cheaper at some times; key shown only once |
| Local (Ollama) | free, only electricity | no account needed | speed depends on your PC; the storyteller hands out simple missions, long stories need a larger model; needs about 2.5–6.2 GB disk space and is weaker on complex tasks |
| Your own AI | depends on the provider | full freedom | at your own risk; Settings, “Add your own AI” |

You decide which service you use. The table only lists the differences. If you set up two services, the second one takes over when the first one pauses.
Tips to save quota:
• “View screen” (look) is on by default. Turn it off under Settings if you do not need it – this saves requests and tokens.
• In the game under Speaks up choose “Only when asked” so the companion does not talk unasked.
• On 429/rate limit wait briefly, switch model or top up credit.
• The budget slider in the game only limits game credits, not your AI provider's tokens.
• Only use official provider pages and never expose your key publicly. The key is stored only in your config.json (a ChatGPT login in chatgpt-zugang.txt).

6. Watching the radio
On the bridge you see your crew's radio messages. “Show details” adds the technical messages. Both are gone when you quit Wingvox. Wingvox writes nothing to a file by itself. For a bug report, click “Save error report” under Settings → Help. Names are replaced as far as Wingvox recognises them, and nothing is sent.

7. Test call without the game
At the bottom of the bridge you can write a question to your AI even when the game is not running. It counts like any other request to your AI service.

8. Connect automatically
Under Settings you turn “Connect crew automatically” on or off. When on, the crew connects as soon as the game is running and a save is loaded, and disconnects when you quit the game. If you close the window meanwhile, Wingvox keeps running next to the clock. “Quit Wingvox” under Settings ends it completely.

9. Something not working?
The button “Something not working?” on the bridge checks in order: game found, key valid (small test request), AI reachable, local AI running (restarted if needed) and connection to the game. At the end it says “Everything ready.” or names the missing step. You also find help there with the settings in the game. “Check now” on the AI page shows whether your AI works properly.

If Wingvox does not start: restart the PC and try again. If that does not help, describe the problem on Discord, ideally with a picture of the error window.

10. Licence and responsibility
Wingvox is free software under the GNU GPLv3. The notes on liability and responsibility are under Settings and in the README. What is new in each version is listed in the README.
