# Changelog

## [1.249.1](https://github.com/diillson/chatcli/compare/v1.249.0...v1.249.1) (2026-12-30)


### Bug Fixes

* **coder:** hand a command to the user as a code block instead of refusing it ([#2145](https://github.com/diillson/chatcli/issues/2145)) ([e808fe8](https://github.com/diillson/chatcli/commit/e808fe8d0b7a56db5ca7177d07737b9ed52761aa))
* **coder:** open the per-turn reminder with the choice between handing over and acting ([#2148](https://github.com/diillson/chatcli/issues/2148)) ([e2cad34](https://github.com/diillson/chatcli/commit/e2cad34779e68a0ed9ad6305d6443f9bacedae34))
* **coder:** send back any unfinished plan left next to code with nothing run ([#2147](https://github.com/diillson/chatcli/issues/2147)) ([68b9b3a](https://github.com/diillson/chatcli/commit/68b9b3a1eb7ee01dcfb2ce7d5f6e11c50b392ce3))

## [1.249.0](https://github.com/diillson/chatcli/compare/v1.248.1...v1.249.0) (2026-12-30)


### Features

* **acp:** complete subcommands, list models and run [@command](https://github.com/command) over ACP ([#2142](https://github.com/diillson/chatcli/issues/2142)) ([c0cae55](https://github.com/diillson/chatcli/commit/c0cae557f1c4140250e42c7dac52b25d47e3a3a7))

## [1.248.1](https://github.com/diillson/chatcli/compare/v1.248.0...v1.248.1) (2026-12-28)


### Bug Fixes

* **context:** let callers wait for the embedding warm-up ([#2140](https://github.com/diillson/chatcli/issues/2140)) ([d313fe8](https://github.com/diillson/chatcli/commit/d313fe872e0e6d2a01d3aab12dd07c5c1918dd3d))

## [1.248.0](https://github.com/diillson/chatcli/compare/v1.247.0...v1.248.0) (2026-12-25)


### Features

* **web:** operator blocklist for the web tools ([#2130](https://github.com/diillson/chatcli/issues/2130)) ([1472685](https://github.com/diillson/chatcli/commit/14726859b761f247fb58a9d4784bab55d5a8c9e6))


### Bug Fixes

* **agent:** read-only actions of a batch run after an earlier action fails ([#2129](https://github.com/diillson/chatcli/issues/2129)) ([17a180c](https://github.com/diillson/chatcli/commit/17a180c4817b3a9833019ddc44f3a93c723c413f))
* **context:** embedding warm-up no longer races with a context refresh ([#2131](https://github.com/diillson/chatcli/issues/2131)) ([366fc37](https://github.com/diillson/chatcli/commit/366fc3776d21a653da6125844180a9f3f0cf451a))

## [1.247.0](https://github.com/diillson/chatcli/compare/v1.246.0...v1.247.0) (2026-12-22)


### Features

* **catalog:** add Claude Opus 5.6, Sonnet 5.6 and Gemini Helium and move the defaults ([#2127](https://github.com/diillson/chatcli/issues/2127)) ([79bfbc6](https://github.com/diillson/chatcli/commit/79bfbc646bb0bd550a30b971b070efe41b4be09d))

## [1.246.0](https://github.com/diillson/chatcli/compare/v1.245.0...v1.246.0) (2026-12-21)


### Features

* **browser:** open local files inside the workspace ([#2124](https://github.com/diillson/chatcli/issues/2124)) ([9febf46](https://github.com/diillson/chatcli/commit/9febf46561c141e024d3262ab3f0b126af4b212e))


### Bug Fixes

* **llm:** stop resending timed-out turns and show retries while waiting ([#2123](https://github.com/diillson/chatcli/issues/2123)) ([124216e](https://github.com/diillson/chatcli/commit/124216ee24371b58b6bb0d5374027674b173a99c))
* **scheduler:** keep a pruned job's trail removed while a run is still writing ([#2126](https://github.com/diillson/chatcli/issues/2126)) ([26d44ac](https://github.com/diillson/chatcli/commit/26d44acd2c21bbb112af48e19fb273df05c2a686))

## [1.245.0](https://github.com/diillson/chatcli/compare/v1.244.0...v1.245.0) (2026-12-17)


### Features

* **vision:** deliver images natively on every provider ([#2116](https://github.com/diillson/chatcli/issues/2116)) ([27efd34](https://github.com/diillson/chatcli/commit/27efd3431a8d74b2411c25cb7b9358e21f098dfe))
* **web:** let the list of views be resized and hidden ([#2117](https://github.com/diillson/chatcli/issues/2117)) ([a247689](https://github.com/diillson/chatcli/commit/a2476891205a3dc2ceb71407bc787fdbab05f2c5))

## [1.244.0](https://github.com/diillson/chatcli/compare/v1.243.1...v1.244.0) (2026-12-16)


### Features

* **web:** show the live dashboard, decisions and graphs in the web UI ([#2114](https://github.com/diillson/chatcli/issues/2114)) ([45ee802](https://github.com/diillson/chatcli/commit/45ee8023111bd16eb5c5f02515bac1fe43e771d1))

## [1.243.1](https://github.com/diillson/chatcli/compare/v1.243.0...v1.243.1) (2026-12-15)


### Bug Fixes

* **mcp:** send tool calls to the server as the model wrote them ([#2112](https://github.com/diillson/chatcli/issues/2112)) ([1a4359e](https://github.com/diillson/chatcli/commit/1a4359ede1e11626eadc319470cf46594e7d2908))

## [1.243.0](https://github.com/diillson/chatcli/compare/v1.242.0...v1.243.0) (2026-12-15)


### Features

* **mcp:** log in with a pre-registered OAuth client ([#2106](https://github.com/diillson/chatcli/issues/2106)) ([201e453](https://github.com/diillson/chatcli/commit/201e45329ad75d68e0a3892edf7cbba010f476f6))
* **mcp:** read the server configs of other MCP clients ([#2107](https://github.com/diillson/chatcli/issues/2107)) ([ea6b931](https://github.com/diillson/chatcli/commit/ea6b9318026abf309e8272476b0f5e9f9bbf5c50))


### Bug Fixes

* **scheduler:** take the job lock where an edit can meet a fire ([#2109](https://github.com/diillson/chatcli/issues/2109)) ([dc79d0b](https://github.com/diillson/chatcli/commit/dc79d0b6e3fd574f3f62d134d658dd148931056d))

## [1.242.0](https://github.com/diillson/chatcli/compare/v1.241.0...v1.242.0) (2026-12-15)


### Features

* **catalog:** add GPT-6.3 Astra, GLM-5.4 and MiniMax M4 and drop retired models ([#2101](https://github.com/diillson/chatcli/issues/2101)) ([164b962](https://github.com/diillson/chatcli/commit/164b96266b319307e0bf6764d097aad1602b1c63))


### Bug Fixes

* **auth:** stop retrying a dead Anthropic refresh token on a retired endpoint ([#2100](https://github.com/diillson/chatcli/issues/2100)) ([ed11857](https://github.com/diillson/chatcli/commit/ed1185750c585b0d6e54fe749eee8f55376e3228))
* **moa:** suggest models that are still served when none is configured ([#2103](https://github.com/diillson/chatcli/issues/2103)) ([87bbe32](https://github.com/diillson/chatcli/commit/87bbe32064ee2f55c76b14c2ad1fcb317fe0161e))

## [1.241.0](https://github.com/diillson/chatcli/compare/v1.240.1...v1.241.0) (2026-12-14)


### Features

* **bots:** give a bot an end by date, time, cron expression or number of runs ([#2095](https://github.com/diillson/chatcli/issues/2095)) ([668f4ec](https://github.com/diillson/chatcli/commit/668f4ec6335f657764dfeafae6aef0491950a46c))

## [1.240.1](https://github.com/diillson/chatcli/compare/v1.240.0...v1.240.1) (2026-12-14)


### Bug Fixes

* **bots:** leave a deleted bot out of the fleet's numbers ([#2093](https://github.com/diillson/chatcli/issues/2093)) ([b75ac54](https://github.com/diillson/chatcli/commit/b75ac54f398a7894cc2374b8009c0ab9547f1847))

## [1.240.0](https://github.com/diillson/chatcli/compare/v1.239.0...v1.240.0) (2026-12-14)


### Features

* **bots:** pick a bot's model from the provider's list in the web form ([#2091](https://github.com/diillson/chatcli/issues/2091)) ([5ac3cdd](https://github.com/diillson/chatcli/commit/5ac3cddcfc6c7950f623de031b644e1440d960d5))


### Bug Fixes

* **agent:** do not take unexecuted tool-call markup as a worker's final answer ([#2090](https://github.com/diillson/chatcli/issues/2090)) ([cfd6e2f](https://github.com/diillson/chatcli/commit/cfd6e2f85561f2a81575b4278c96e13741da50f5))

## [1.239.0](https://github.com/diillson/chatcli/compare/v1.238.0...v1.239.0) (2026-12-13)


### Features

* **bots:** give a bot its own model and make a refused run a failed run ([#2082](https://github.com/diillson/chatcli/issues/2082)) ([41e832c](https://github.com/diillson/chatcli/commit/41e832c0ac27705c4e65bf66eac5f61c70f54291))
* **bots:** read a bot's trail, follow it live and see its numbers ([#2084](https://github.com/diillson/chatcli/issues/2084)) ([2fe09f6](https://github.com/diillson/chatcli/commit/2fe09f69e3cd0d5e4b97ca7dc20366e9109f37a0))
* **scheduler:** deliver a result to a file, an HTTP API or a database ([#2085](https://github.com/diillson/chatcli/issues/2085)) ([8b5e84a](https://github.com/diillson/chatcli/commit/8b5e84a97384d4c2180c7f683a674b3b3a767bb6))
* **scheduler:** deliver a result to DynamoDB, MongoDB, DocumentDB or a plugin ([#2086](https://github.com/diillson/chatcli/issues/2086)) ([6213229](https://github.com/diillson/chatcli/commit/6213229e8d5888017f6ef4ccef33e250fdf198bd))
* **scheduler:** keep a trail of what each run did, step by step ([#2083](https://github.com/diillson/chatcli/issues/2083)) ([6e2cc73](https://github.com/diillson/chatcli/commit/6e2cc73a6baa994c92ab3208862572b4dac0b5c1))
* **web:** manage bots from the web UI, with their trail and numbers ([#2087](https://github.com/diillson/chatcli/issues/2087)) ([8bd6537](https://github.com/diillson/chatcli/commit/8bd6537cc4e36c4511add0bcad94af7f5a709a51))


### Bug Fixes

* **cli:** run read commands and status checks without a prompt to approve them ([#2081](https://github.com/diillson/chatcli/issues/2081)) ([86aea15](https://github.com/diillson/chatcli/commit/86aea15525f9ba46d4de53a13da8327667fd1caf))
* **coder:** run from the JSON envelope when called as a tool by name ([#2088](https://github.com/diillson/chatcli/issues/2088)) ([79b3dba](https://github.com/diillson/chatcli/commit/79b3dbaa748d6faa7702a6ee39e5c59c4974b7c6))

## [1.238.0](https://github.com/diillson/chatcli/compare/v1.237.0...v1.238.0) (2026-12-13)


### Features

* **bots:** add recurring agent bots with a tool and a command to manage them ([#2078](https://github.com/diillson/chatcli/issues/2078)) ([e37f720](https://github.com/diillson/chatcli/commit/e37f72096232cf26b08a32e5a4b341442e503205))
* **scheduler:** edit a queued job in place and run it on demand ([#2076](https://github.com/diillson/chatcli/issues/2076)) ([79649ca](https://github.com/diillson/chatcli/commit/79649ca0a952bedab8515847c613dfc07001b040))
* **scheduler:** give scheduled agent runs MCP tools and deliver results to chat ([#2075](https://github.com/diillson/chatcli/issues/2075)) ([771f3a5](https://github.com/diillson/chatcli/commit/771f3a504a9be88be18bfda1cbf6306f8c961f87))
* **scheduler:** let a recurring job survive a failed run ([#2077](https://github.com/diillson/chatcli/issues/2077)) ([fbcb08d](https://github.com/diillson/chatcli/commit/fbcb08d91dc8c0722a7495497dbc4322b21821e2))
* **scheduler:** run agent tasks, prompts and shell in the daemon ([#2074](https://github.com/diillson/chatcli/issues/2074)) ([6089663](https://github.com/diillson/chatcli/commit/60896638867daea4acbe3c6c3a44920c79815cb5))


### Bug Fixes

* **providerhost:** honour the plugin start timeout and kill a plugin that never answers ([#2080](https://github.com/diillson/chatcli/issues/2080)) ([e72b2d0](https://github.com/diillson/chatcli/commit/e72b2d071c0cc9797ac485ed5a8a070b7f625e74))

## [1.237.0](https://github.com/diillson/chatcli/compare/v1.236.2...v1.237.0) (2026-12-12)


### Features

* **llm:** add NVIDIA as a built-in provider ([#2071](https://github.com/diillson/chatcli/issues/2071)) ([da007b3](https://github.com/diillson/chatcli/commit/da007b30e43d09cf9f49cb4c835451a958588abb))
* **llm:** add NVIDIA image, embeddings and partner model catalog ([#2072](https://github.com/diillson/chatcli/issues/2072)) ([85b7d01](https://github.com/diillson/chatcli/commit/85b7d01af84272eaeab6ff6d8b9008954a97fe8f))
* **provider:** let provider plugins give their models aliases ([#2070](https://github.com/diillson/chatcli/issues/2070)) ([5717a88](https://github.com/diillson/chatcli/commit/5717a88c2de03d136f574299406262945a64d3ab))

## [1.236.2](https://github.com/diillson/chatcli/compare/v1.236.1...v1.236.2) (2026-12-11)


### Bug Fixes

* **cli:** deliver pasted text to the model intact ([#2067](https://github.com/diillson/chatcli/issues/2067)) ([04a6cf7](https://github.com/diillson/chatcli/commit/04a6cf775aed2cb5082ad602f8db37377071fe29))
* **cli:** let the shell keep its redirections in direct commands ([#2069](https://github.com/diillson/chatcli/issues/2069)) ([7b0b792](https://github.com/diillson/chatcli/commit/7b0b792241a3ecc635c6b386bb6e8b7c66a5fd33))

## [1.236.1](https://github.com/diillson/chatcli/compare/v1.236.0...v1.236.1) (2026-12-11)


### Bug Fixes

* **build:** Go 1.27.5 and x/net v0.64.0 for the HTTP/2 fix (GO-2026-7052) ([#2065](https://github.com/diillson/chatcli/issues/2065)) ([c34614e](https://github.com/diillson/chatcli/commit/c34614e8bdc05d7677600ceded5a7dd0373efe0d))
* **coder:** keep HTML entities literal inside JSON tool args ([#2064](https://github.com/diillson/chatcli/issues/2064)) ([5ae9870](https://github.com/diillson/chatcli/commit/5ae9870294a54142434a76f17cdfc85dafe6607a))

## [1.236.0](https://github.com/diillson/chatcli/compare/v1.235.3...v1.236.0) (2026-12-09)


### Features

* **provider:** let dialect plugins adapt endpoints, query, headers and body ([#2062](https://github.com/diillson/chatcli/issues/2062)) ([01a8e83](https://github.com/diillson/chatcli/commit/01a8e83b16bf6b0cc705ad78c0eb313b5757781b))

## [1.235.3](https://github.com/diillson/chatcli/compare/v1.235.2...v1.235.3) (2026-12-09)


### Bug Fixes

* **agent:** offer builtins under function names every provider accepts ([#2058](https://github.com/diillson/chatcli/issues/2058)) ([36c784e](https://github.com/diillson/chatcli/commit/36c784e886be1ad0cff8ac7890a00ebc533c7455))
* **llm:** send every tool under a name all providers accept ([#2060](https://github.com/diillson/chatcli/issues/2060)) ([d6eff06](https://github.com/diillson/chatcli/commit/d6eff069dc764c2ad79d59bdc7eb903e1ccc16f0))

## [1.235.2](https://github.com/diillson/chatcli/compare/v1.235.1...v1.235.2) (2026-12-09)


### Bug Fixes

* **providers:** serve a provider plugin on its authEnv credential ([#2056](https://github.com/diillson/chatcli/issues/2056)) ([a38b252](https://github.com/diillson/chatcli/commit/a38b25244d4d4c52d56e2df84843cba972359953))

## [1.235.1](https://github.com/diillson/chatcli/compare/v1.235.0...v1.235.1) (2026-12-07)


### Bug Fixes

* **operator:** show the AI analysis, policy headers and cluster state the console was hiding ([#2052](https://github.com/diillson/chatcli/issues/2052)) ([a151193](https://github.com/diillson/chatcli/commit/a1511935c0c9997c0732b6d691e1e64eca5775dc))

## [1.235.0](https://github.com/diillson/chatcli/compare/v1.234.0...v1.235.0) (2026-12-07)


### Features

* **dash:** give the live dashboard and the mind page the graph page's look ([#2047](https://github.com/diillson/chatcli/issues/2047)) ([656bf74](https://github.com/diillson/chatcli/commit/656bf742eecd6bf573a9dd1b180a8140d102eaa5))
* **graphview:** rings, honeycomb and circle layouts with a fan-out per type ([#2046](https://github.com/diillson/chatcli/issues/2046)) ([c7864dc](https://github.com/diillson/chatcli/commit/c7864dcfbbbc1feb896ad0ce0271e368d874e01e))
* **mcp:** give the sign-in callback page the graph page's look ([#2051](https://github.com/diillson/chatcli/issues/2051)) ([43fb113](https://github.com/diillson/chatcli/commit/43fb113758f3d832ef6fa2484f4d301eef1331a2))
* **operator:** give the AIOps console the graph page's look ([#2050](https://github.com/diillson/chatcli/issues/2050)) ([a0ee8a6](https://github.com/diillson/chatcli/commit/a0ee8a6f6176e733912e4336783197009fec41ef))
* **server:** send a skill's bundled files to remote clients ([#2044](https://github.com/diillson/chatcli/issues/2044)) ([cd5f753](https://github.com/diillson/chatcli/commit/cd5f753eed5ef85e145361721edf831916f68a3c))
* **skills:** author and evolve skills as packages, not only instructions ([#2043](https://github.com/diillson/chatcli/issues/2043)) ([2eb9dcc](https://github.com/diillson/chatcli/commit/2eb9dccb7b13f8d3178ba7ec0533e4bf6b4fa02c))
* **skills:** show the files a skill bundles wherever the skill is injected ([#2042](https://github.com/diillson/chatcli/issues/2042)) ([2487689](https://github.com/diillson/chatcli/commit/24876896e0d81a735535a37b0293bfb744ba1ce3))
* **taskgraph:** give the task graph dashboard the graph page's look ([#2048](https://github.com/diillson/chatcli/issues/2048)) ([15cbbaa](https://github.com/diillson/chatcli/commit/15cbbaa866b854f00703b71e1c15657ca532c530))
* **webui:** give the web UI the graph page's look ([#2049](https://github.com/diillson/chatcli/issues/2049)) ([87a630b](https://github.com/diillson/chatcli/commit/87a630b6f903e4d9719ed3fa658761ea0549cc8b))


### Bug Fixes

* **skills:** keep skill knowledge reachable past the injection budget ([#2041](https://github.com/diillson/chatcli/issues/2041)) ([9a531ce](https://github.com/diillson/chatcli/commit/9a531ceb963fdedbbf648405cd558cc344f04e3d))

## [1.234.0](https://github.com/diillson/chatcli/compare/v1.233.0...v1.234.0) (2026-12-06)


### Features

* **agent:** explain delegation, routing, memory and context decisions ([#2034](https://github.com/diillson/chatcli/issues/2034)) ([76da47b](https://github.com/diillson/chatcli/commit/76da47b9a018f9b9ad14a3561381ed671fe20a13))
* **agent:** explain skill, model and loop decisions as they happen ([#2033](https://github.com/diillson/chatcli/issues/2033)) ([597aa94](https://github.com/diillson/chatcli/commit/597aa946b341d34200f98240dce8b1d891555b71))
* **agent:** share reasoning from workers and chat with the decisions page ([#2037](https://github.com/diillson/chatcli/issues/2037)) ([f08d573](https://github.com/diillson/chatcli/commit/f08d5731ebfd64b67cb8cb590e1d7be851853e99))
* **cli:** add /mind to watch a running agent decide ([#2035](https://github.com/diillson/chatcli/issues/2035)) ([52c3ddb](https://github.com/diillson/chatcli/commit/52c3ddb4e905fe0009d3a8c0092333bd38a68922))
* **pulse:** record why the engine decided, not only what ran ([#2032](https://github.com/diillson/chatcli/issues/2032)) ([aff43f3](https://github.com/diillson/chatcli/commit/aff43f3f9592a6d2c583aa8d82ea9ab083cf4652))
* **web:** show agent decisions in the web UI and to the dash tool ([#2036](https://github.com/diillson/chatcli/issues/2036)) ([3c81545](https://github.com/diillson/chatcli/commit/3c81545cebbfd9e77c5767db6f1301a94a3ddc60))

## [1.233.0](https://github.com/diillson/chatcli/compare/v1.232.1...v1.233.0) (2026-12-05)


### Features

* **agent:** let squad agents ask each other and wait for the answer ([#2029](https://github.com/diillson/chatcli/issues/2029)) ([f93e388](https://github.com/diillson/chatcli/commit/f93e3887a58865c78fff9f78a40930c7c617c952))
* **atrest:** format v3 with SHA-512 key derivation and a key per payload ([#2021](https://github.com/diillson/chatcli/issues/2021)) ([33fe879](https://github.com/diillson/chatcli/commit/33fe879f9f5bbd66680d8951b6d3faf56fb86a3b))
* **plugins:** hybrid post-quantum plugin signatures with authenticated key upgrade ([#2023](https://github.com/diillson/chatcli/issues/2023)) ([9d7df20](https://github.com/diillson/chatcli/commit/9d7df207cfaeea3a075fe1f9084adcfa53e824c6))
* **security:** post-quantum TLS key exchange policy across CLI, server and operator ([#2024](https://github.com/diillson/chatcli/issues/2024)) ([7f4c1a9](https://github.com/diillson/chatcli/commit/7f4c1a963d0ce672d939d21fc7c7283c00d80a5f))
* **security:** SHA-512 for the audit chain, workspace trust, own webhooks and store names ([#2026](https://github.com/diillson/chatcli/issues/2026)) ([a61fb8d](https://github.com/diillson/chatcli/commit/a61fb8d6e52595c7f8bed6192c5f2e3aec109693))
* **server:** post-quantum JWT with ML-DSA-87, HS512 and a token issuing command ([#2025](https://github.com/diillson/chatcli/issues/2025)) ([b17d593](https://github.com/diillson/chatcli/commit/b17d59357a25675c4db07ea5d79225cbd6b990ee))
* **update:** hybrid post-quantum release signatures, Ed25519 and ML-DSA-87 ([#2022](https://github.com/diillson/chatcli/issues/2022)) ([bc825e1](https://github.com/diillson/chatcli/commit/bc825e1e0b2b7d962137cad8cb5d56035cb4070c))
* **web:** add a team room that shows the squad working ([#2028](https://github.com/diillson/chatcli/issues/2028)) ([63c6295](https://github.com/diillson/chatcli/commit/63c6295a8a0a356e378454dd53fdd224dfaef987))
* **web:** create and manage the team from the team room ([#2030](https://github.com/diillson/chatcli/issues/2030)) ([236e8dc](https://github.com/diillson/chatcli/commit/236e8dc4168b02be2b3aa7f42bc41ba611cbb7ab))

## [1.232.1](https://github.com/diillson/chatcli/compare/v1.232.0...v1.232.1) (2026-11-23)


### Bug Fixes

* **plugins:** stop pending and running reloads when the manager closes ([#2016](https://github.com/diillson/chatcli/issues/2016)) ([cc7f473](https://github.com/diillson/chatcli/commit/cc7f473075d81eaf036f7230815580e395863578))
* **pulse:** register the session snapshotter before the recorder starts ([#2012](https://github.com/diillson/chatcli/issues/2012)) ([be7eb6d](https://github.com/diillson/chatcli/commit/be7eb6d4bb43258cad234384172f751eab50b21a))

## [1.232.0](https://github.com/diillson/chatcli/compare/v1.231.1...v1.232.0) (2026-11-20)


### Features

* **catalog:** GPT-6.2 Astra and Sol, Gemini 4 Neon and Hydrogen and the Mythos line across providers ([#1992](https://github.com/diillson/chatcli/issues/1992)) ([ed88a68](https://github.com/diillson/chatcli/commit/ed88a682463f0b4408115de7937aa8a83a011ea3))
* **llm:** default to GPT-6.2 Sol, effort above high on OpenAI, MiniMax H3 Image and no task budget on Bedrock ([#1994](https://github.com/diillson/chatcli/issues/1994)) ([fbd55d4](https://github.com/diillson/chatcli/commit/fbd55d437174bcfd35c248f53a99b878ceb12ead))

## [1.231.1](https://github.com/diillson/chatcli/compare/v1.231.0...v1.231.1) (2026-11-16)


### Bug Fixes

* **update:** name the GitHub rate limit on the release check and stop retrying into it ([#1977](https://github.com/diillson/chatcli/issues/1977)) ([3cac6e9](https://github.com/diillson/chatcli/commit/3cac6e9089bcc7dc3bc180dabaa150fcf03d261d))

## [1.231.0](https://github.com/diillson/chatcli/compare/v1.230.0...v1.231.0) (2026-11-15)


### Features

* **cli:** offer the chat to coder handoff on the web UI, ACP and MCP ([#1975](https://github.com/diillson/chatcli/issues/1975)) ([a017a96](https://github.com/diillson/chatcli/commit/a017a9625ab253e62a10bb04a1c790d56ab4a929))

## [1.230.0](https://github.com/diillson/chatcli/compare/v1.229.0...v1.230.0) (2026-11-13)


### Features

* **cli:** give /proc, /taskgraph, /channel and /moa tool parity ([#1971](https://github.com/diillson/chatcli/issues/1971)) ([444d5c8](https://github.com/diillson/chatcli/commit/444d5c846c2e9282da0939523011dc2566998650))
* **cli:** give the knowledge commands and tools the same verbs ([#1970](https://github.com/diillson/chatcli/issues/1970)) ([0f3ded9](https://github.com/diillson/chatcli/commit/0f3ded97ee7564245df2fee8375d6a2e5ca748d6))
* **cli:** per-session processes, safe park prune and the onyx flat turn ([#1973](https://github.com/diillson/chatcli/issues/1973)) ([8b57635](https://github.com/diillson/chatcli/commit/8b57635fd0a7a711a9e06e8d39f17b4365901a33))
* **scheduler:** run /wait in the background and announce when it ends ([#1956](https://github.com/diillson/chatcli/issues/1956)) ([6373fbc](https://github.com/diillson/chatcli/commit/6373fbc836c8f02a5a8e32cb18f293e071f19153))
* **squad:** give /board, /mail and /agents the verbs their tools have ([#1968](https://github.com/diillson/chatcli/issues/1968)) ([458e0a3](https://github.com/diillson/chatcli/commit/458e0a38e61149d1785589163d3bd9d7feb7b8e4))
* **tools:** level context, mcp and park tools with their commands ([#1969](https://github.com/diillson/chatcli/issues/1969)) ([4fc9880](https://github.com/diillson/chatcli/commit/4fc98805adf355c52e79ce1d5124334b46bea17c))
* **ui:** flat panels and a live turn status for the onyx themes ([#1965](https://github.com/diillson/chatcli/issues/1965)) ([872f1ec](https://github.com/diillson/chatcli/commit/872f1ecd5118ba71c47e97b7382f964d6263375d))
* **ui:** onyx, a monochrome theme with plain glyphs ([#1964](https://github.com/diillson/chatcli/issues/1964)) ([9f0ea64](https://github.com/diillson/chatcli/commit/9f0ea646d97ec1c54117729bd37a11acfe9d8c9c))


### Bug Fixes

* **build:** Go 1.27.4 for the net/http fix (GO-2026-6859) ([#1960](https://github.com/diillson/chatcli/issues/1960)) ([1f00e82](https://github.com/diillson/chatcli/commit/1f00e82eb509fe154469cd6dd41fa0cce435026e))
* **cli:** honor /hooks reload, report what /switch ignores, keep graphview data ([#1962](https://github.com/diillson/chatcli/issues/1962)) ([a2a69d8](https://github.com/diillson/chatcli/commit/a2a69d8f6a56ac43867f15c77b38bae8c6dc756c))
* **cli:** make Ctrl+C cancel the running slash command instead of quitting ([#1954](https://github.com/diillson/chatcli/issues/1954)) ([44032b6](https://github.com/diillson/chatcli/commit/44032b6d987bb84c354719a8343ef9dba0a68a33))
* **cli:** never hold the prompt from a command typed during a turn ([#1967](https://github.com/diillson/chatcli/issues/1967)) ([7fd093f](https://github.com/diillson/chatcli/commit/7fd093f60dcc036b9c336d65e7f17f44d0328572))
* **cli:** stop mistyped commands from running an action ([#1961](https://github.com/diillson/chatcli/issues/1961)) ([52e2c67](https://github.com/diillson/chatcli/commit/52e2c676f5298840b0c5b5b012226cc5f576bce9))
* **coder:** allow reading a system binary that is a link out of its directory ([#1959](https://github.com/diillson/chatcli/issues/1959)) ([0a02628](https://github.com/diillson/chatcli/commit/0a02628d688e530ec4882d875e1fd77919ac2c8c))
* **coder:** keep a half-typed line out of the answer to a permission prompt ([#1957](https://github.com/diillson/chatcli/issues/1957)) ([74fbeff](https://github.com/diillson/chatcli/commit/74fbefff49f00da80eae2dba4dd0aa7475917bff))
* **mcp:** register stdio close and log hooks without racing the reader ([#1972](https://github.com/diillson/chatcli/issues/1972)) ([b13c0ad](https://github.com/diillson/chatcli/commit/b13c0ad09c435da9f4f52bf59c261d5741c2d095))
* **scheduler:** make the agent tool's wait honor its interval and timeout ([#1955](https://github.com/diillson/chatcli/issues/1955)) ([d2513d4](https://github.com/diillson/chatcli/commit/d2513d4c94ac4e4e5fe6fee0d077ad5311cf38a9))
* **scheduler:** show a waiting job as polling, not overdue and failed ([#1953](https://github.com/diillson/chatcli/issues/1953)) ([a5e009b](https://github.com/diillson/chatcli/commit/a5e009b43f3af0e297b39a521d8022ba904385cc))
* **tools:** let default-on options be turned off, and make /connect strict ([#1966](https://github.com/diillson/chatcli/issues/1966)) ([4505c3d](https://github.com/diillson/chatcli/commit/4505c3dca55429fb8ba777fcabf81841b9c968b4))
* **tools:** read tool arguments the way the agent loop delivers them ([#1958](https://github.com/diillson/chatcli/issues/1958)) ([1a6e977](https://github.com/diillson/chatcli/commit/1a6e9772bf17b7ed2207ad8b45c9adaf74645b66))
* **tts:** repin the kokoro voice model upstream replaced in place ([#1974](https://github.com/diillson/chatcli/issues/1974)) ([2440a7d](https://github.com/diillson/chatcli/commit/2440a7d7fc8ce7b8ecd0355ba9b62ae9b4a98946))

## [1.229.0](https://github.com/diillson/chatcli/compare/v1.228.1...v1.229.0) (2026-11-10)


### Features

* **catalog:** Fable 5.2, Gemini 4 Carbon, GPT-6.1 Terra, Kimi K3.1 Pro and MiniMax M3.1 Flash across providers ([#1951](https://github.com/diillson/chatcli/issues/1951)) ([3debc6c](https://github.com/diillson/chatcli/commit/3debc6c60a56803daaff99dea119d76b5d35a461))

## [1.228.1](https://github.com/diillson/chatcli/compare/v1.228.0...v1.228.1) (2026-11-08)


### Bug Fixes

* **operator:** clone repositories with go-git on a distroless image ([#1935](https://github.com/diillson/chatcli/issues/1935)) ([3a38d57](https://github.com/diillson/chatcli/commit/3a38d57b4c630f9b8ee55498881c90310690ddcf))

## [1.228.0](https://github.com/diillson/chatcli/compare/v1.227.0...v1.228.0) (2026-11-03)


### Features

* **cli:** add /restart to reopen on the installed version after an update ([#1930](https://github.com/diillson/chatcli/issues/1930)) ([bdf3387](https://github.com/diillson/chatcli/commit/bdf33879e5f7fbe77711585585e0d4ca080b7662))
* **update:** retry every network step of the update, configurable, with a 5 second default backoff ([#1934](https://github.com/diillson/chatcli/issues/1934)) ([bb5efa9](https://github.com/diillson/chatcli/commit/bb5efa99823527551289d46b79dac9ef220d9829))


### Bug Fixes

* **chat:** never return an empty reply after knowledge, memory or pull rounds ([#1928](https://github.com/diillson/chatcli/issues/1928)) ([8953b1c](https://github.com/diillson/chatcli/commit/8953b1c71f7018b85f7929b8ef57bf5df4d39474))
* **imagegen:** refuse retired image models at the factory and drop the Amazon Bedrock request shapes ([#1931](https://github.com/diillson/chatcli/issues/1931)) ([be6dbda](https://github.com/diillson/chatcli/commit/be6dbda043af915525173d6bd652150b3c1041c4)), closes [#1364](https://github.com/diillson/chatcli/issues/1364)
* **pricing:** flip Gemini 3.6/3.7/3.8 Flash to the 2027 price on its date ([#1933](https://github.com/diillson/chatcli/issues/1933)) ([5c0b801](https://github.com/diillson/chatcli/commit/5c0b801ba3db62a51ef694b567b2527fda880b5c)), closes [#1345](https://github.com/diillson/chatcli/issues/1345)

## [1.227.0](https://github.com/diillson/chatcli/compare/v1.226.0...v1.227.0) (2026-10-30)


### Features

* **catalog:** add Gemini 4 Argon with its dated price and implicit-only caching ([#1909](https://github.com/diillson/chatcli/issues/1909)) ([e65e236](https://github.com/diillson/chatcli/commit/e65e2366de9ae3fe572f6e0a7b371106afd4a404))


### Bug Fixes

* **cost:** count Gemini thinking in the session output and on every Gemini wire ([#1910](https://github.com/diillson/chatcli/issues/1910)) ([db40ad6](https://github.com/diillson/chatcli/commit/db40ad638ae54146ffec7b16187b2f66c929c3ad))
* **deps:** bump golang.org/x/net to v0.62.0 for GO-2026-6866 and GO-2026-6860 ([#1907](https://github.com/diillson/chatcli/issues/1907)) ([232a44a](https://github.com/diillson/chatcli/commit/232a44af7d669d63ddb1e0bfcbc4062c691c188a))
* **vision:** probe listing-registered models and pick describers that can see ([#1906](https://github.com/diillson/chatcli/issues/1906)) ([3651043](https://github.com/diillson/chatcli/commit/36510433f512cecdd20af521444901a9224002db))

## [1.226.0](https://github.com/diillson/chatcli/compare/v1.225.0...v1.226.0) (2026-10-24)


### Features

* **security:** read one sealed file in plaintext with /config security reveal ([#1892](https://github.com/diillson/chatcli/issues/1892)) ([896ac5b](https://github.com/diillson/chatcli/commit/896ac5b73da8eecf605f11e72c875bac7c1760e5))


### Bug Fixes

* **graphview:** render memory graphs of thousands of notes without the layout diverging ([#1890](https://github.com/diillson/chatcli/issues/1890)) ([75c61e5](https://github.com/diillson/chatcli/commit/75c61e551cf26252d585223d5f17e497a402d6df))
* **memory:** a not-due extraction attempt no longer drops a due one ([#1893](https://github.com/diillson/chatcli/issues/1893)) ([8401bc8](https://github.com/diillson/chatcli/commit/8401bc82cc50727b173dbbdf066a02ac19ef6347))

## [1.225.0](https://github.com/diillson/chatcli/compare/v1.224.0...v1.225.0) (2026-10-24)


### Features

* **context:** context documents as linked notes, with [@knowledge](https://github.com/knowledge) links ([#1879](https://github.com/diillson/chatcli/issues/1879)) ([298b265](https://github.com/diillson/chatcli/commit/298b2650d3e6ff63ba003c6d2bf2b4549f6f96e1))
* **memory:** durable explicit links between notes (links.json) ([#1878](https://github.com/diillson/chatcli/issues/1878)) ([f48b763](https://github.com/diillson/chatcli/commit/f48b763c5d2cd21ae2e79f66fb41280efc948aac))
* **memory:** keep an Obsidian vault of the memory graph in sync ([#1883](https://github.com/diillson/chatcli/issues/1883)) ([6fe833d](https://github.com/diillson/chatcli/commit/6fe833d4dbbb27e5f52175d5e07b1cd10c0579da))
* **memory:** link notes explicitly with [@memory](https://github.com/memory) link and /memory link ([#1882](https://github.com/diillson/chatcli/issues/1882)) ([52113ec](https://github.com/diillson/chatcli/commit/52113eca5efae8232be4da6333debe166101973f))
* **memory:** Obsidian vault writer (pkg/vault) ([#1880](https://github.com/diillson/chatcli/issues/1880)) ([8538a9d](https://github.com/diillson/chatcli/commit/8538a9d6ea013a341cefe8b6efd66740795311b0))
* **memory:** the knowledge graph as a vault of linked notes ([#1881](https://github.com/diillson/chatcli/issues/1881)) ([65574de](https://github.com/diillson/chatcli/commit/65574de572e96c9510f16a1a8e2bef6c74f17ae4))
* **memory:** typed links, backlinks and wikilink resolution in the knowledge graph ([#1877](https://github.com/diillson/chatcli/issues/1877)) ([b1a315c](https://github.com/diillson/chatcli/commit/b1a315c0de2fa9601e09eabbe52453f80d1307f3))
* **session:** search several phrasings at once and find sessions by meaning ([#1887](https://github.com/diillson/chatcli/issues/1887)) ([d17d750](https://github.com/diillson/chatcli/commit/d17d750f0e26f253e796b080a0513ca99c68e0ef))


### Bug Fixes

* **registry:** honor the environment overrides on the first run ([#1885](https://github.com/diillson/chatcli/issues/1885)) ([d4bd93e](https://github.com/diillson/chatcli/commit/d4bd93e3548f99640e9ddf16aae388f630c2aa19))
* **vision:** let off-catalog models see, and recover a turn whose images are refused ([#1886](https://github.com/diillson/chatcli/issues/1886)) ([ab0d169](https://github.com/diillson/chatcli/commit/ab0d16993b792b9b62c4e75dacd40e407f7b038a))

## [1.224.0](https://github.com/diillson/chatcli/compare/v1.223.0...v1.224.0) (2026-10-23)


### Features

* **agent:** a failed action no longer discards its independent siblings, and transient read failures retry once ([#1849](https://github.com/diillson/chatcli/issues/1849)) ([961b452](https://github.com/diillson/chatcli/commit/961b4528c4c0bda15a379a27e816a8aa547f4ef3))
* **agent:** todo blocked and cancelled statuses; plain-text content in the XML tool protocol ([#1868](https://github.com/diillson/chatcli/issues/1868)) ([b7a0eb1](https://github.com/diillson/chatcli/commit/b7a0eb1eb4592cc81c4251265a0d1a586cd93dfb))
* **agent:** tool results past their cap are saved to disk and previewed to the budget ([#1848](https://github.com/diillson/chatcli/issues/1848)) ([af8b374](https://github.com/diillson/chatcli/commit/af8b3745124c1f24f899ab1b289e694d7f2c7114))
* **browser:** [@browser](https://github.com/browser) 1.1.0 with text, find, clear, downloads, response bodies, headless identity and seen screenshots ([#1857](https://github.com/diillson/chatcli/issues/1857)) ([87e5f5f](https://github.com/diillson/chatcli/commit/87e5f5f00cca5dd0414f780f36c0364266c3d3d9))
* **browser:** page scan v2, real mouse clicks, editor-aware typing and bot-challenge detection ([#1843](https://github.com/diillson/chatcli/issues/1843)) ([2dc1d2c](https://github.com/diillson/chatcli/commit/2dc1d2cde418c129c0678a0484e6ada09b32776c))
* **catalog:** English scaffolding for the tool catalog and describe several tools in one call ([#1854](https://github.com/diillson/chatcli/issues/1854)) ([6abf4b1](https://github.com/diillson/chatcli/commit/6abf4b1b9f5046589d892e661dbad2a10478008f))
* **coder:** exact patch with ambiguity refusal, closest-line hint, indentation tolerance and --all ([#1847](https://github.com/diillson/chatcli/issues/1847)) ([72b6731](https://github.com/diillson/chatcli/commit/72b6731a24de10da8507140c75db975369cf108c))
* **coder:** git-show, git-blame, find, move, delete and stat; English engine; every builtin as a native tool ([#1859](https://github.com/diillson/chatcli/issues/1859)) ([9e79d07](https://github.com/diillson/chatcli/commit/9e79d07f22613253d5e34752b8d18dcd3af79e87))
* **forge:** review, merge, check out, close and undraft PRs, create and close issues, rerun workflows, filter CI logs, filtered listings ([#1851](https://github.com/diillson/chatcli/issues/1851)) ([9a10b6d](https://github.com/diillson/chatcli/commit/9a10b6dfdbd1126cc629e39e6016e9bb6bdb6e8c))
* **hub:** park cancel across processes and remote agent transcripts ([#1867](https://github.com/diillson/chatcli/issues/1867)) ([4b43169](https://github.com/diillson/chatcli/commit/4b431693733f4813171ca6abcfdb58870680a4f8))
* **plugins:** board edit/delete/unassign, mail peek, park cancel, agents wait/transcript ([#1860](https://github.com/diillson/chatcli/issues/1860)) ([36e145a](https://github.com/diillson/chatcli/commit/36e145a37e1ecb73c7809c9b6c8b9f2903a1fa70))
* **plugins:** capability parity across the builtin tools ([#1845](https://github.com/diillson/chatcli/issues/1845)) ([23cd4db](https://github.com/diillson/chatcli/commit/23cd4dbf0e1e46ada64fc8140ec3c52b0c54a2a9))
* **plugins:** diff builtin for unified diffs and patch apply ([#1866](https://github.com/diillson/chatcli/issues/1866)) ([fc20496](https://github.com/diillson/chatcli/commit/fc2049615f593522539d24cb520d00edea9e4182))
* **plugins:** json builtin for structured-data reads ([#1862](https://github.com/diillson/chatcli/issues/1862)) ([777990e](https://github.com/diillson/chatcli/commit/777990e69e4c431b3fe236960f0abf27ea649ea8))
* **plugins:** keep large responses on disk and page the spec listing ([#1856](https://github.com/diillson/chatcli/issues/1856)) ([f6d7770](https://github.com/diillson/chatcli/commit/f6d777025ac89616b9d68f02e86132c4d77ac577))
* **plugins:** list facts with ids, preview and by-id forget; append and reword tasks ([#1855](https://github.com/diillson/chatcli/issues/1855)) ([35b11ad](https://github.com/diillson/chatcli/commit/35b11adcb4280abb386fd9dc5829557cca5b4914))
* **plugins:** lsp rename, implementation and workspace symbols; compress files ([#1864](https://github.com/diillson/chatcli/issues/1864)) ([4657ea0](https://github.com/diillson/chatcli/commit/4657ea03b2dd3434833d3e0a6b164efdecadf7b5))
* **plugins:** registry credentials from the environment; taskgraph background run ([#1865](https://github.com/diillson/chatcli/issues/1865)) ([142e9b5](https://github.com/diillson/chatcli/commit/142e9b58275851e2b6db59ae93cc34c9ef5c3b6f))
* **plugins:** scheduler pause/resume, search modes, multi-file read, tree limits, osv lockfiles and wikipedia sections ([#1858](https://github.com/diillson/chatcli/issues/1858)) ([bdcc974](https://github.com/diillson/chatcli/commit/bdcc9740fb7165e80a31fe65fbb92bc1f6be7b4a))
* **plugins:** secrets scanner and archive builtins ([#1861](https://github.com/diillson/chatcli/issues/1861)) ([b6bd953](https://github.com/diillson/chatcli/commit/b6bd953debce087e8ab9ed382b7713cccbb94468))
* **proc:** wait until a process prints a line or exits, and grep its logs ([#1853](https://github.com/diillson/chatcli/issues/1853)) ([74b38ee](https://github.com/diillson/chatcli/commit/74b38ee69b88f7914eeb76839218bed6c58922a8))
* **recall:** calendar-day ages, graded session search, [@date](https://github.com/date) and a completeness protocol ([#1871](https://github.com/diillson/chatcli/issues/1871)) ([6ece9b0](https://github.com/diillson/chatcli/commit/6ece9b072166782799decf339bcd4bb21c36edf6))
* **web:** webfetch returns what an error page said and accepts any 2xx; websearch never searches its own JSON ([#1850](https://github.com/diillson/chatcli/issues/1850)) ([742daf5](https://github.com/diillson/chatcli/commit/742daf58d3877402ac0f96d0ff262b34d996ce2c))


### Bug Fixes

* **agent:** ask again when a coder response leaks function-call markup instead of ending the task ([#1875](https://github.com/diillson/chatcli/issues/1875)) ([5b8d280](https://github.com/diillson/chatcli/commit/5b8d2805b3f4edea8b22a1c8d941efa34682d826))
* **build:** Go 1.27.3 for the crypto/x509 fix (CVE-2026-111943, GO-2026-6809) ([#1846](https://github.com/diillson/chatcli/issues/1846)) ([99a2c18](https://github.com/diillson/chatcli/commit/99a2c18bec0e7a8a75279c0309582ccf4e012499))
* **compress:** hand [@session](https://github.com/session) and [@memory](https://github.com/memory) output to the model whole ([#1869](https://github.com/diillson/chatcli/issues/1869)) ([f202374](https://github.com/diillson/chatcli/commit/f2023742ec1f246f2da7d54af5d81cb531c9159d))
* **imagegen:** stop TestKnownModels from requiring a model on its shutdown day ([#1876](https://github.com/diillson/chatcli/issues/1876)) ([0bcad4c](https://github.com/diillson/chatcli/commit/0bcad4c7e7517e92dc39e8285cb6970c7f323ba7))
* **plugins:** keep a park token prefix as text through the argv form ([#1870](https://github.com/diillson/chatcli/issues/1870)) ([4da094d](https://github.com/diillson/chatcli/commit/4da094de416aceb045c4cc6ef7ba79a2e8dc97dc))

## [1.223.0](https://github.com/diillson/chatcli/compare/v1.222.0...v1.223.0) (2026-10-20)


### Features

* **config:** move the whole state directory with CHATCLI_STATE_DIR ([#1835](https://github.com/diillson/chatcli/issues/1835)) ([b7f0992](https://github.com/diillson/chatcli/commit/b7f099270bd768ef6675f50316699ab7716d8ccd))
* **memory:** date flags and dated hits for session and memory recall ([#1840](https://github.com/diillson/chatcli/issues/1840)) ([320c1d9](https://github.com/diillson/chatcli/commit/320c1d93ab3e21584c53934d2778ce1af7916cb7))
* **memory:** pin the date ChatCLI reasons about with CHATCLI_NOW ([#1833](https://github.com/diillson/chatcli/issues/1833)) ([0fcbc66](https://github.com/diillson/chatcli/commit/0fcbc663197e28ab1e4490595796b9e02bca2da8))


### Bug Fixes

* **agent:** read tool call arguments that contain an apostrophe ([#1842](https://github.com/diillson/chatcli/issues/1842)) ([c6416c1](https://github.com/diillson/chatcli/commit/c6416c1e12faaab861c1a3e0f9da693d59adc985))
* **auth:** renew an OAuth token once across processes ([#1836](https://github.com/diillson/chatcli/issues/1836)) ([6eb3ae0](https://github.com/diillson/chatcli/commit/6eb3ae0779181632ec179b5782860860a067b930))
* **memory:** measure saved-session ages from the reference time ([#1837](https://github.com/diillson/chatcli/issues/1837)) ([299f548](https://github.com/diillson/chatcli/commit/299f548247ec823526c953799e547ef1f115a2cb))
* **oneshot:** bound the stdin read by --timeout ([#1839](https://github.com/diillson/chatcli/issues/1839)) ([88bcf6f](https://github.com/diillson/chatcli/commit/88bcf6f12c536a3fd5388aebbec901ea2f55c98e))
* **text:** never cut a UTF-8 character in half when capping text ([#1838](https://github.com/diillson/chatcli/issues/1838)) ([2e3806c](https://github.com/diillson/chatcli/commit/2e3806c835e98d49b196ffdd1e6da200c361643a))

## [1.222.0](https://github.com/diillson/chatcli/compare/v1.221.3...v1.222.0) (2026-10-19)


### Features

* **evals:** read a files: entry from disk with the !file tag ([#1830](https://github.com/diillson/chatcli/issues/1830)) ([21e2341](https://github.com/diillson/chatcli/commit/21e2341cd926c79b3205fe6a21d35554b66bcfb2))


### Bug Fixes

* **evals:** resolve a relative --bin against the current directory ([#1832](https://github.com/diillson/chatcli/issues/1832)) ([34e85fc](https://github.com/diillson/chatcli/commit/34e85fc5c119a584222ee54199cf300db390c2e8))

## [1.221.3](https://github.com/diillson/chatcli/compare/v1.221.2...v1.221.3) (2026-10-17)


### Bug Fixes

* **server:** drain for a few seconds after SIGTERM so rolling updates do not drop new connections ([#1820](https://github.com/diillson/chatcli/issues/1820)) ([c3d9074](https://github.com/diillson/chatcli/commit/c3d907468150fdcafe739d7f5b220a67c58c746a))

## [1.221.2](https://github.com/diillson/chatcli/compare/v1.221.1...v1.221.2) (2026-10-17)


### Bug Fixes

* **operator:** keep the at-rest key when the Instance is deleted and retry write conflicts quietly ([#1818](https://github.com/diillson/chatcli/issues/1818)) ([5616342](https://github.com/diillson/chatcli/commit/56163422a90adf03d2d1ae8ba0957de5ed4b3c09))

## [1.221.1](https://github.com/diillson/chatcli/compare/v1.221.0...v1.221.1) (2026-10-17)


### Bug Fixes

* **atrest:** let use-keychain move the key file when the keychain holds another key ([#1816](https://github.com/diillson/chatcli/issues/1816)) ([d25cbd1](https://github.com/diillson/chatcli/commit/d25cbd1e4f59e110befbf20608f017c7da252c4f))

## [1.221.0](https://github.com/diillson/chatcli/compare/v1.220.0...v1.221.0) (2026-10-17)


### Features

* **atrest:** encrypt at rest by default in Kubernetes, key in a Secret ([#1814](https://github.com/diillson/chatcli/issues/1814)) ([3c23c7f](https://github.com/diillson/chatcli/commit/3c23c7f3391ab522f840e9f478c0a94fa064ed92))
* **atrest:** encrypt local data at rest by default with an OS keychain key ([#1812](https://github.com/diillson/chatcli/issues/1812)) ([eef99e9](https://github.com/diillson/chatcli/commit/eef99e9b89d8105ffa24a316e98eb72be1165185))
* **atrest:** passphrase-protected recovery file to save and restore the recovery key ([#1813](https://github.com/diillson/chatcli/issues/1813)) ([bf2fcbd](https://github.com/diillson/chatcli/commit/bf2fcbd804e2c09e05f0d343981af47733822ae4))
* **moa:** layered cross-review rounds with rotated peers and stance panel ([#1800](https://github.com/diillson/chatcli/issues/1800)) ([3128b0f](https://github.com/diillson/chatcli/commit/3128b0f3fde159003fc75a61037b802712eda45c))
* **plugins:** version every builtin tool and show the model all its arguments ([#1807](https://github.com/diillson/chatcli/issues/1807)) ([34f93cd](https://github.com/diillson/chatcli/commit/34f93cdcd8d99861de7d0ce7c797d98cda8ed5ef))
* **pulse:** report everything ChatCLI does on the live dashboard ([#1805](https://github.com/diillson/chatcli/issues/1805)) ([35c00fa](https://github.com/diillson/chatcli/commit/35c00faf52f0781259cf1435546c25ff68319231))
* **recall:** page long originals and find lines with match ([#1806](https://github.com/diillson/chatcli/issues/1806)) ([51b5c0a](https://github.com/diillson/chatcli/commit/51b5c0af56e313d779a352bf7d0d304b408e8e09))


### Bug Fixes

* **coder:** let [@recall](https://github.com/recall) and [@memory](https://github.com/memory) reads run without confirmation ([#1802](https://github.com/diillson/chatcli/issues/1802)) ([1042c99](https://github.com/diillson/chatcli/commit/1042c9933be48de1b59aba5bb0b6c3916d88663b))
* **moa:** give [@moa](https://github.com/moa) members the prompt alone and honor layers from the agent ([#1803](https://github.com/diillson/chatcli/issues/1803)) ([4448d53](https://github.com/diillson/chatcli/commit/4448d5364dd7219e22c86688fa7cb0d07cc9413a))
* **moa:** put [@moa](https://github.com/moa) whole answers after the synthesis ([#1804](https://github.com/diillson/chatcli/issues/1804)) ([4b0632d](https://github.com/diillson/chatcli/commit/4b0632d67432bc2eb758fd6839222af778b4b3e9))
* **xai:** send the prompt when the history does not end with it ([#1799](https://github.com/diillson/chatcli/issues/1799)) ([815e770](https://github.com/diillson/chatcli/commit/815e770e73817ab789e37d5b9249396ee814c930))

## [1.220.0](https://github.com/diillson/chatcli/compare/v1.219.0...v1.220.0) (2026-10-16)


### Features

* **moa:** show each panel member's position and where the answers diverged ([#1797](https://github.com/diillson/chatcli/issues/1797)) ([4531828](https://github.com/diillson/chatcli/commit/45318283785d7d65724d95443bd5f78bf3dfddec))

## [1.219.0](https://github.com/diillson/chatcli/compare/v1.218.0...v1.219.0) (2026-10-15)


### Features

* **docs-flatten:** describe every image a doc references, asking before large runs ([#1794](https://github.com/diillson/chatcli/issues/1794)) ([29405e5](https://github.com/diillson/chatcli/commit/29405e56fb0788c8c228a9b08d2a30a4cd98170f))


### Bug Fixes

* **cli:** no daily-spend or vocabulary write after a surface shuts down ([#1795](https://github.com/diillson/chatcli/issues/1795)) ([d813a4b](https://github.com/diillson/chatcli/commit/d813a4b6f0d1991ce5c4553e7558b493ed8af832))

## [1.218.0](https://github.com/diillson/chatcli/compare/v1.217.0...v1.218.0) (2026-10-15)


### Features

* **docs-flatten:** describe referenced images by default ([#1792](https://github.com/diillson/chatcli/issues/1792)) ([2607bc4](https://github.com/diillson/chatcli/commit/2607bc4c721d350b7fe664456ef2f4d29f13a605))

## [1.217.0](https://github.com/diillson/chatcli/compare/v1.216.2...v1.217.0) (2026-10-15)


### Features

* **docs-flatten:** images and diagrams become knowledge instead of being dropped ([#1790](https://github.com/diillson/chatcli/issues/1790)) ([bb4094f](https://github.com/diillson/chatcli/commit/bb4094f3e4f85e476f18a4b7d4f1f14f92602375))
* **image:** current image catalog, live model listing, Bedrock regions and model switching for the AI ([#1788](https://github.com/diillson/chatcli/issues/1788)) ([d4315f9](https://github.com/diillson/chatcli/commit/d4315f92266939e446afcafd632656df39bdd5ee))
* **pdf:** PDF input across every provider and surface ([#1791](https://github.com/diillson/chatcli/issues/1791)) ([0f2ca02](https://github.com/diillson/chatcli/commit/0f2ca02327785cf67758e120cb47c6d7f839c8a1))

## [1.216.2](https://github.com/diillson/chatcli/compare/v1.216.1...v1.216.2) (2026-10-14)


### Bug Fixes

* **imagegen:** edit on the active backend in its own contract, never on another account ([#1786](https://github.com/diillson/chatcli/issues/1786)) ([e24b2d2](https://github.com/diillson/chatcli/commit/e24b2d2b84a8fcafbd0085106ab8ea3cd5a2d34f))

## [1.216.1](https://github.com/diillson/chatcli/compare/v1.216.0...v1.216.1) (2026-10-14)


### Bug Fixes

* **skills:** triggers match accents and plurals, updates keep frontmatter, reasoning activates skills ([#1784](https://github.com/diillson/chatcli/issues/1784)) ([080133f](https://github.com/diillson/chatcli/commit/080133fb6bd57eecab0c2baf31bd447866876ff2))

## [1.216.0](https://github.com/diillson/chatcli/compare/v1.215.5...v1.216.0) (2026-10-14)


### Features

* **cli:** /models alias of /model ([#1777](https://github.com/diillson/chatcli/issues/1777)) ([ce9cbf4](https://github.com/diillson/chatcli/commit/ce9cbf43333005e7f1df03959750d67a5921aeaf))
* **plugins:** one quarantine command for tool and provider plugins ([54880e9](https://github.com/diillson/chatcli/commit/54880e9d6af4d6dd987ba8815ab3146a11269ade))
* **plugins:** trust a plugin publisher once instead of copying keys ([#1781](https://github.com/diillson/chatcli/issues/1781)) ([4db85db](https://github.com/diillson/chatcli/commit/4db85dbcfeae87971e346fafa4f52afa509262b8))
* **providerhost:** anthropic, gemini and responses dialects for provider plugins ([#1782](https://github.com/diillson/chatcli/issues/1782)) ([94f922a](https://github.com/diillson/chatcli/commit/94f922a94e4f1a4f55ef8891faf3469ba51fbaae))
* **providerhost:** load provider plugins as first-class providers ([54880e9](https://github.com/diillson/chatcli/commit/54880e9d6af4d6dd987ba8815ab3146a11269ade))
* **providerproto:** provider plugin protocol, Go SDK and conformance kit ([#1775](https://github.com/diillson/chatcli/issues/1775)) ([aa2f1a2](https://github.com/diillson/chatcli/commit/aa2f1a25d27887695087d840c67dfb44351ca04e))
* **server:** provider plugins in the server, operator and Helm chart ([#1783](https://github.com/diillson/chatcli/issues/1783)) ([662b9df](https://github.com/diillson/chatcli/commit/662b9dff62a32f11a06e071e16cbd42284430018))


### Bug Fixes

* **auth:** publish the credential key atomically on first run ([#1779](https://github.com/diillson/chatcli/issues/1779)) ([ba4bbad](https://github.com/diillson/chatcli/commit/ba4bbad7455d62a1fec38653c84035ca6e64c3cf))
* **cli:** only the terminal's owner may change it, fixing the REPL after /web ([#1780](https://github.com/diillson/chatcli/issues/1780)) ([e096158](https://github.com/diillson/chatcli/commit/e096158fbf99d253c45a47fec15a24210cc25c20))
* **providerhost:** quote crash output reliably and use crypto jitter ([54880e9](https://github.com/diillson/chatcli/commit/54880e9d6af4d6dd987ba8815ab3146a11269ade))

## [1.215.5](https://github.com/diillson/chatcli/compare/v1.215.4...v1.215.5) (2026-10-13)


### Bug Fixes

* **coder:** recover unbalanced args envelope and reject corrupted base64 ([#1772](https://github.com/diillson/chatcli/issues/1772)) ([5d7390e](https://github.com/diillson/chatcli/commit/5d7390efe4fe8f4749bf3e7eb939aa7e4ce6b3a7))

## [1.215.4](https://github.com/diillson/chatcli/compare/v1.215.3...v1.215.4) (2026-10-13)


### Bug Fixes

* **deps:** consolidate dependabot batch of 2026-10-13 for root and operator ([#1770](https://github.com/diillson/chatcli/issues/1770)) ([584c014](https://github.com/diillson/chatcli/commit/584c014cecc137056a38f530de8ec907a8cb8b7c)), closes [#1756](https://github.com/diillson/chatcli/issues/1756) [#1757](https://github.com/diillson/chatcli/issues/1757) [#1758](https://github.com/diillson/chatcli/issues/1758) [#1759](https://github.com/diillson/chatcli/issues/1759) [#1760](https://github.com/diillson/chatcli/issues/1760) [#1761](https://github.com/diillson/chatcli/issues/1761) [#1762](https://github.com/diillson/chatcli/issues/1762) [#1763](https://github.com/diillson/chatcli/issues/1763) [#1764](https://github.com/diillson/chatcli/issues/1764) [#1765](https://github.com/diillson/chatcli/issues/1765) [#1766](https://github.com/diillson/chatcli/issues/1766) [#1767](https://github.com/diillson/chatcli/issues/1767) [#1768](https://github.com/diillson/chatcli/issues/1768) [#1769](https://github.com/diillson/chatcli/issues/1769)

## [1.215.3](https://github.com/diillson/chatcli/compare/v1.215.2...v1.215.3) (2026-10-11)


### Bug Fixes

* **auth:** cap the OAuth token-endpoint response size ([#1754](https://github.com/diillson/chatcli/issues/1754)) ([861a0bb](https://github.com/diillson/chatcli/commit/861a0bb61d60e0e32e6fcca8005a300e8077f6ae))

## [1.215.2](https://github.com/diillson/chatcli/compare/v1.215.1...v1.215.2) (2026-10-11)


### Bug Fixes

* **atrest:** bind cost, CCR and pending memory stores to their path ([f535b2c](https://github.com/diillson/chatcli/commit/f535b2c63f9ec75030eed7e7021a0b78ba6528ec))
* **auth:** fail closed when the credential key cannot be read ([45a9a5f](https://github.com/diillson/chatcli/commit/45a9a5faa0daa45625278d0b83c0d16360e7fcab))
* **coder:** classify the exact exec command for the read-only auto-allow ([f750160](https://github.com/diillson/chatcli/commit/f750160648a01903615cf5013a08e41f46b454f4))
* **coder:** close command and path injection in the coder tools ([2ebbc06](https://github.com/diillson/chatcli/commit/2ebbc06a689c4a74ab213a7abea6d03550df2131))
* **gateway:** require a sender allowlist on every chat adapter ([0621549](https://github.com/diillson/chatcli/commit/0621549602cb0346ca3dd424ea73068c1a85eaa1))
* **gateway:** sign webhook traffic and guard attachment URLs ([24cf554](https://github.com/diillson/chatcli/commit/24cf554eadcfc88ab10febbc8214c22023b4cdd4))
* **mcp:** bind MCP OAuth tokens to the configured server URL ([951fe24](https://github.com/diillson/chatcli/commit/951fe24b8e090eae86bf8edb13a788916b1e6c91))
* **mcp:** validate the OAuth authorization server and confine MCP redirects ([352c54c](https://github.com/diillson/chatcli/commit/352c54cd1064f76415c79689cc7da64372c374e7))
* **operator:** enforce trust boundaries for the AIOps pipeline ([51466b2](https://github.com/diillson/chatcli/commit/51466b29b2909bfb0438691ab75b79b07a812753))
* **plugins:** execute the verified bytes and never let a plugin shadow a built-in ([435528d](https://github.com/diillson/chatcli/commit/435528d29b25ff59f2432b24f2e153c10c9550c3))
* **plugins:** guard browser navigation and harden web tool egress ([f380090](https://github.com/diillson/chatcli/commit/f38009024ad42e875810932e99e69643d742313a))
* **provision:** fill in the pinned digests of the engine and model archives ([2e8d83e](https://github.com/diillson/chatcli/commit/2e8d83ef5eedfcae4c79f490d5d8a7665376c9f2))
* **provision:** pin embedded engine and model digests and confine tar extraction ([b81b668](https://github.com/diillson/chatcli/commit/b81b66839a0ba05efc4868793aadf4d04d88e800))
* **redact:** cover current key formats in the redactor and HTTP logs ([3623409](https://github.com/diillson/chatcli/commit/3623409c5709d06ab07f3795977f72ad53705877))
* **registry:** match the skills.sh snapshot digest scheme ([48a3b2a](https://github.com/diillson/chatcli/commit/48a3b2a72476e0153b941026aed029a1590b54dc))
* **registry:** validate skills.sh snapshot paths in OS form and verify their hash ([6b8fbfa](https://github.com/diillson/chatcli/commit/6b8fbfa3b2bea18b591c2ea2fc0ff034a0f3c572))
* **security:** deny unattended policy asks and operator-gate exec elevation ([71dfbcd](https://github.com/diillson/chatcli/commit/71dfbcd8436f0e83b67798035f13dd30584e6d6d))
* **security:** load project configuration only from trusted workspaces ([8b88a9f](https://github.com/diillson/chatcli/commit/8b88a9f25127cc5e92b1a129491a1416fdbdb90d))
* **server:** isolate saved sessions per principal and refuse client endpoints ([aba4c6d](https://github.com/diillson/chatcli/commit/aba4c6d00860b293c831628739de0c01908ebb94))
* **server:** report a refused client provider_config as InvalidArgument ([9cb5883](https://github.com/diillson/chatcli/commit/9cb5883c9f45a311f0fc0774901023efaa57728a))
* **server:** restrict agent providers to admin callers ([ff02bbd](https://github.com/diillson/chatcli/commit/ff02bbd5cdfc839c0903440c4c6aebf903050e6c))
* **state:** keep the state directory and its stores owner-only ([e425b00](https://github.com/diillson/chatcli/commit/e425b00d13091620f421692c2a31989edf1329c1))
* **taskgraph:** guard the dashboard with a token and an exact Host ([55eca95](https://github.com/diillson/chatcli/commit/55eca9559fed2d897daa8b7026e0433c8e3e7e06))
* **update:** embed the release signing public key ([789a667](https://github.com/diillson/chatcli/commit/789a6673596ecea01659ae0d3ece76c6c5380457))
* **update:** verify a signed checksums.txt and accept only strict semver tags ([b60eb2a](https://github.com/diillson/chatcli/commit/b60eb2a0653bbd3a66be14d45554506a0daef59c))
* **webui:** serve the page only with the token and stop embedding it ([8e5c45c](https://github.com/diillson/chatcli/commit/8e5c45c67c87507b05958e248fb8748a3dbd6646))

## [1.215.1](https://github.com/diillson/chatcli/compare/v1.215.0...v1.215.1) (2026-10-10)


### Bug Fixes

* **docker:** health-check the server image with chatcli itself ([#1750](https://github.com/diillson/chatcli/issues/1750)) ([424843a](https://github.com/diillson/chatcli/commit/424843a626e3a9f584c93287821d1da3d2951082))
* **gateway:** close the webhook channel delivery gaps ([#1749](https://github.com/diillson/chatcli/issues/1749)) ([380f706](https://github.com/diillson/chatcli/commit/380f706daf375c45a845515c6a82494b07e8eb3f))

## [1.215.0](https://github.com/diillson/chatcli/compare/v1.214.0...v1.215.0) (2026-10-10)


### Features

* **cli:** paint the startup banner with the teal brand ramp ([#1748](https://github.com/diillson/chatcli/issues/1748)) ([5f6b9c9](https://github.com/diillson/chatcli/commit/5f6b9c9a26593c62f45404c956d956d48934d791))
* **ui:** paint the startup banner with the ChatCLI gradient ([#1740](https://github.com/diillson/chatcli/issues/1740)) ([ed39abb](https://github.com/diillson/chatcli/commit/ed39abb5ebd643676cd97982d376ed16876debf8))
* **web:** switch MCP servers and pinned skills from the page, complete command arguments ([#1741](https://github.com/diillson/chatcli/issues/1741)) ([907813a](https://github.com/diillson/chatcli/commit/907813ac598fb7d027e80bf18cb5f75f9124201a))


### Bug Fixes

* **chat:** offer the coder handoff instead of telling the user to type /coder ([#1745](https://github.com/diillson/chatcli/issues/1745)) ([23770e6](https://github.com/diillson/chatcli/commit/23770e6026298796639a97927cee300955dec5df))
* **config:** default to models the providers serve today ([#1746](https://github.com/diillson/chatcli/issues/1746)) ([bfa99e3](https://github.com/diillson/chatcli/commit/bfa99e3c02c2212647f71de7d621eb599941528f))
* **gateway:** deliver long Discord replies, surface Slack errors, fail closed on WhatsApp verification ([#1743](https://github.com/diillson/chatcli/issues/1743)) ([97e1742](https://github.com/diillson/chatcli/commit/97e1742bd1afc876c1d40964eac6126578b91545))
* **webfetch:** close the headless browser when chatcli exits, however it exits ([#1747](https://github.com/diillson/chatcli/issues/1747)) ([e6d0001](https://github.com/diillson/chatcli/commit/e6d0001ebaf095f2e8c60116b24147b650fbb1fe))

## [1.214.0](https://github.com/diillson/chatcli/compare/v1.213.1...v1.214.0) (2026-10-09)


### Features

* **eval:** chatcli eval, an offline evaluation harness ([fbb0eaf](https://github.com/diillson/chatcli/commit/fbb0eaf125325361fce20eb092e0fabb0af3ccee))
* **help:** generate /help and chatcli --help from one command registry ([#1737](https://github.com/diillson/chatcli/issues/1737)) ([a46961b](https://github.com/diillson/chatcli/commit/a46961b9a1d176223f0863e00e127864407c44cc))


### Bug Fixes

* **coder:** deny policy asks at once when a one-shot has no terminal ([fbb0eaf](https://github.com/diillson/chatcli/commit/fbb0eaf125325361fce20eb092e0fabb0af3ccee))
* **docs-flatten:** drop inline SVG drawings from flattened MDX ([#1739](https://github.com/diillson/chatcli/issues/1739)) ([9f5cbaf](https://github.com/diillson/chatcli/commit/9f5cbafd3be73b9dfbd5afc5b0dc170be6016f18))
* **eval:** never fire user hooks inside an eval run ([#1738](https://github.com/diillson/chatcli/issues/1738)) ([591eeac](https://github.com/diillson/chatcli/commit/591eeacfbdeb37a4dba4c06642d272231f278c91))

## [1.213.1](https://github.com/diillson/chatcli/compare/v1.213.0...v1.213.1) (2026-10-09)


### Bug Fixes

* **coder:** render coder and agent output in the active language, with English tool markers ([#1733](https://github.com/diillson/chatcli/issues/1733)) ([d4ee91c](https://github.com/diillson/chatcli/commit/d4ee91cadd3ed0ba857879913b716ecaccb7de84))
* **deps:** build with Go 1.27.2 and golang.org/x/net v0.60.0 ([#1734](https://github.com/diillson/chatcli/issues/1734)) ([492eb9c](https://github.com/diillson/chatcli/commit/492eb9cbcbe64e49605556e9e85950e68d38c5bf))
* **web:** join the memory worker when headless surfaces shut down ([#1731](https://github.com/diillson/chatcli/issues/1731)) ([f954b14](https://github.com/diillson/chatcli/commit/f954b14a98def20c4e31c4de3c51fa95a16e8c7e))

## [1.213.0](https://github.com/diillson/chatcli/compare/v1.212.2...v1.213.0) (2026-10-08)


### Features

* **catalog:** Sonnet 5.5, Haiku 5.5 and GPT-6.1 Sol across providers, long-context and cache pricing matched to the vendors' pages ([#1729](https://github.com/diillson/chatcli/issues/1729)) ([5ed0683](https://github.com/diillson/chatcli/commit/5ed0683f337d3a62a82c6f5f66a51c73acf4d508))

## [1.212.2](https://github.com/diillson/chatcli/compare/v1.212.1...v1.212.2) (2026-10-05)


### Bug Fixes

* **deps:** bump go modules and pin patched alpine packages in operator image ([#1727](https://github.com/diillson/chatcli/issues/1727)) ([dac0bc4](https://github.com/diillson/chatcli/commit/dac0bc4c88a19153e1d87cf4433d212d32b7744d)), closes [#1722](https://github.com/diillson/chatcli/issues/1722) [#1723](https://github.com/diillson/chatcli/issues/1723) [#1724](https://github.com/diillson/chatcli/issues/1724) [#1725](https://github.com/diillson/chatcli/issues/1725)

## [1.212.1](https://github.com/diillson/chatcli/compare/v1.212.0...v1.212.1) (2026-09-29)


### Bug Fixes

* **operator:** recover probe and alert stream quickly after a rollout ([#1720](https://github.com/diillson/chatcli/issues/1720)) ([841b53b](https://github.com/diillson/chatcli/commit/841b53b3b471959e1f1d46585d3dfbfee6af5660))

## [1.212.0](https://github.com/diillson/chatcli/compare/v1.211.2...v1.212.0) (2026-09-28)


### Features

* **web:** serve the session slash commands in the browser and run templates as turns ([#1713](https://github.com/diillson/chatcli/issues/1713)) ([d2e3d9a](https://github.com/diillson/chatcli/commit/d2e3d9a2d64e812416d3525a3d0ee9a8f92e251d))


### Bug Fixes

* **deploy:** make the charts and raw manifests install, probe and document truthfully ([#1701](https://github.com/diillson/chatcli/issues/1701)) ([cf509a0](https://github.com/diillson/chatcli/commit/cf509a08c4362e6c4d068c41a2fd04eb38295ba0))
* **deploy:** stop server chart rollouts deadlocking on the sessions volume and keep memory out of it ([#1718](https://github.com/diillson/chatcli/issues/1718)) ([cd22dc9](https://github.com/diillson/chatcli/commit/cd22dc91adf15514f4209cec5e181e6118c34c90))
* **deploy:** stop the server chart from serving plaintext under tls.enabled and align compose, RBAC and connect with the server ([#1711](https://github.com/diillson/chatcli/issues/1711)) ([060c803](https://github.com/diillson/chatcli/commit/060c803c06a0978363de303615c25a424332f4ed))
* **operator:** close approval gate bypasses and harden drain and chaos safety ([#1708](https://github.com/diillson/chatcli/issues/1708)) ([1dab650](https://github.com/diillson/chatcli/commit/1dab65080cc8b29fe5c7356185cff436f01b667c))
* **operator:** close resolved SLA violations, count them in compliance and keep every cost booking ([#1710](https://github.com/diillson/chatcli/issues/1710)) ([6360292](https://github.com/diillson/chatcli/commit/6360292304b5b0dc872c7675d41bf06c1eac089f))
* **operator:** harden managed Instance runtime and REST API behavior ([#1702](https://github.com/diillson/chatcli/issues/1702)) ([76090d6](https://github.com/diillson/chatcli/commit/76090d6834e92cca80efc1de6b96391642171f91))
* **operator:** keep SourceRepository credentials out of the clone and verify ssh host keys ([#1716](https://github.com/diillson/chatcli/issues/1716)) ([281982e](https://github.com/diillson/chatcli/commit/281982e1ab7d6320e875ed0e255740e03d6561b1))
* **operator:** make chaos, capacity, auto-resolve and the REST edges report what really happened ([#1712](https://github.com/diillson/chatcli/issues/1712)) ([5750222](https://github.com/diillson/chatcli/commit/5750222895c52b0bdd08ca303c2954a0194c766a))
* **operator:** persist escalation, page SLO exhaustion once and export honest federation and dashboard metrics ([#1709](https://github.com/diillson/chatcli/issues/1709)) ([f5bcff9](https://github.com/diillson/chatcli/commit/f5bcff9f704afb5944cd84ddb3a558192fa3b979))
* **operator:** roll pods on mounted config edits and stop dropping explicit settings ([#1715](https://github.com/diillson/chatcli/issues/1715)) ([d1ccdaa](https://github.com/diillson/chatcli/commit/d1ccdaac62373110dae343a445eb0ccfd65773a3))
* **release:** stop the docs version bump from rewriting prose between two code spans ([#1719](https://github.com/diillson/chatcli/issues/1719)) ([3134108](https://github.com/diillson/chatcli/commit/3134108ff2840c2196ae2a02526da21e31e0bc5f))
* **server:** give each fallback provider its own model and honor the command output cap ([#1714](https://github.com/diillson/chatcli/issues/1714)) ([25c9951](https://github.com/diillson/chatcli/commit/25c9951d1409a658ac255136ebe647a140308bac))
* **server:** refuse to serve open when JWT material fails to load and answer standard gRPC health probes ([#1700](https://github.com/diillson/chatcli/issues/1700)) ([05e8992](https://github.com/diillson/chatcli/commit/05e89920a10064685af4c38f9f55c83c86f88b41))
* **server:** send service logs to stderr in containers and honor the log rotation settings ([#1707](https://github.com/diillson/chatcli/issues/1707)) ([cab30bb](https://github.com/diillson/chatcli/commit/cab30bbee46c91a84b89385ab77b89d46e49ce24))
* **server:** stop the auth failure limiter from throttling valid credentials ([#1706](https://github.com/diillson/chatcli/issues/1706)) ([c436d49](https://github.com/diillson/chatcli/commit/c436d49491919aebc95e1738cbba8d8b27cd7d16))
* **web:** keep image attachments visible to the model and reachable by path ([#1704](https://github.com/diillson/chatcli/issues/1704)) ([134bf34](https://github.com/diillson/chatcli/commit/134bf34443423d5aee12d93be25354eaa903b9c8))
* **web:** make the microphone work with the embedded speech engines ([#1705](https://github.com/diillson/chatcli/issues/1705)) ([33464b1](https://github.com/diillson/chatcli/commit/33464b1e7eb2cb5a6a0f227c5b23e447ee5afa0f))

## [1.211.2](https://github.com/diillson/chatcli/compare/v1.211.1...v1.211.2) (2026-09-26)


### Bug Fixes

* **rpc:** headless chat turns reach the live dashboard and are recorded under the model that served them ([#1684](https://github.com/diillson/chatcli/issues/1684)) ([af2d7c6](https://github.com/diillson/chatcli/commit/af2d7c67f07444342a01a577b97a55e06ccd328f))
* **web:** a bound or cleared live session never refills from the mcp autosave mirror; New binds a fresh web session ([#1682](https://github.com/diillson/chatcli/issues/1682)) ([a3c1c4c](https://github.com/diillson/chatcli/commit/a3c1c4cc5a1204db9cf6f5b5c25912343ed0d7b4))

## [1.211.1](https://github.com/diillson/chatcli/compare/v1.211.0...v1.211.1) (2026-09-26)


### Bug Fixes

* **session:** derive titles from what the user wrote, never from injected context ([#1679](https://github.com/diillson/chatcli/issues/1679)) ([e587620](https://github.com/diillson/chatcli/commit/e5876200e89a393c1753cfb5068e8fc4865e9614))
* **web:** standalone web binds a fresh session and bound terminals skip the exit autosave ([#1681](https://github.com/diillson/chatcli/issues/1681)) ([a0be867](https://github.com/diillson/chatcli/commit/a0be8674571685272d3b6719c9a312a393aa24fd))

## [1.211.0](https://github.com/diillson/chatcli/compare/v1.210.3...v1.211.0) (2026-09-25)


### Features

* **chat:** let the assistant propose switching to coder mode, confirmed by the user ([#1660](https://github.com/diillson/chatcli/issues/1660)) ([ec60bf1](https://github.com/diillson/chatcli/commit/ec60bf12860227a00fb731ea7d9bc2b33473d247))
* **operator:** authenticate to JWT-secured Instances and type the RS256, issuer, audience and operator credential fields ([#1659](https://github.com/diillson/chatcli/issues/1659)) ([d94ef43](https://github.com/diillson/chatcli/commit/d94ef43ef77e4c6485eb694441623feacd373400))
* **operator:** book the tokens the server reports and price replies on the wire ([#1666](https://github.com/diillson/chatcli/issues/1666)) ([42a0eaa](https://github.com/diillson/chatcli/commit/42a0eaab51017dab29883808fbd9fb4067288e64))
* **operator:** integration suite runs the controllers against a real API server ([#1672](https://github.com/diillson/chatcli/issues/1672)) ([4e756d9](https://github.com/diillson/chatcli/commit/4e756d9f926099f41e82478ca98fcbcb8160ec60))
* **operator:** make dash-preview target serves the web dashboard without a cluster ([#1670](https://github.com/diillson/chatcli/issues/1670)) ([42e87e0](https://github.com/diillson/chatcli/commit/42e87e0932aa0d3c3f44156694256c23dd74d734))
* **operator:** probe the running server for version and health, and type mutual TLS on the Instance ([#1661](https://github.com/diillson/chatcli/issues/1661)) ([112a0f4](https://github.com/diillson/chatcli/commit/112a0f491fd132aaf17b1fc95eb5a775ca59e5e1))
* **operator:** restyle the web dashboard to the live dashboard's language ([#1664](https://github.com/diillson/chatcli/issues/1664)) ([6abfb93](https://github.com/diillson/chatcli/commit/6abfb93082e5c92dafdd79380350fd2d8a1306f0))
* **operator:** theme and language switchers on the web dashboard ([#1669](https://github.com/diillson/chatcli/issues/1669)) ([074df23](https://github.com/diillson/chatcli/commit/074df23ddf5605aa368bb70a784426a9cfb8e986))
* **operator:** type the server features, pod scheduling and service account annotations on the Instance ([#1665](https://github.com/diillson/chatcli/issues/1665)) ([5a940b5](https://github.com/diillson/chatcli/commit/5a940b5446a65fa741fe1a9d0f45b3457459b15a))
* **operator:** wire the decision engine, cluster tier, convergence detector, federation checks and audit events ([#1675](https://github.com/diillson/chatcli/issues/1675)) ([761e469](https://github.com/diillson/chatcli/commit/761e469298e666855b63e152541e8696cc712b40))
* **server:** accept RS256 and mTLS as startup credentials, name certificate callers and rate limit by subject ([#1658](https://github.com/diillson/chatcli/issues/1658)) ([acc38eb](https://github.com/diillson/chatcli/commit/acc38eb09b0e4275c0d5c56d3535e21f1713482c))
* **server:** route every prompt RPC through streaming, fallback chain, catalog max tokens and usage attribution ([#1656](https://github.com/diillson/chatcli/issues/1656)) ([fdf3bb2](https://github.com/diillson/chatcli/commit/fdf3bb2231ca30abe7e8d2ea8a7b8878a6fdcc0d))
* **server:** serve the full ChatCLI turn engine over gRPC with ChatTurn, RunCoder, RunAgent and tool RPCs ([#1663](https://github.com/diillson/chatcli/issues/1663)) ([4af42db](https://github.com/diillson/chatcli/commit/4af42dbf12f28af26cedffc0ac6031bf11007915))
* **server:** stream watcher alerts to the operator instead of polling ([#1671](https://github.com/diillson/chatcli/issues/1671)) ([ac79780](https://github.com/diillson/chatcli/commit/ac797809c0cef6e50d3dcb3a0898c8ca4d64f365))
* **web:** /web command opens the browser app on the terminal session, config section and composer routing ([#1678](https://github.com/diillson/chatcli/issues/1678)) ([958233d](https://github.com/diillson/chatcli/commit/958233d28bb3e5a425625034ad86c3b1ed33526c))
* **web:** bundled web application page ([#1677](https://github.com/diillson/chatcli/issues/1677)) ([41044ee](https://github.com/diillson/chatcli/commit/41044eed812e1d79c941156f0fa1364534fbcaf3))
* **web:** local web UI backend on the shared engine with streamed turns and browser permissions ([#1676](https://github.com/diillson/chatcli/issues/1676)) ([914a539](https://github.com/diillson/chatcli/commit/914a539ccaad8f78749cb156603944ff2f74d766))


### Bug Fixes

* **deploy:** repair stale server and operator artifacts and scope the docs version bump ([#1655](https://github.com/diillson/chatcli/issues/1655)) ([3bdb1b4](https://github.com/diillson/chatcli/commit/3bdb1b447af7c0c253c60c007cefdc3eb497d8f2))
* **server:** make the alert stream overflow test deterministic ([#1674](https://github.com/diillson/chatcli/issues/1674)) ([a70ed37](https://github.com/diillson/chatcli/commit/a70ed375157741fd76408fc9a05fab71ca567eed))

## [1.210.3](https://github.com/diillson/chatcli/compare/v1.210.2...v1.210.3) (2026-09-24)


### Bug Fixes

* **coder:** sessions recorded before the plan rename are brought to the new spelling on load and on every run ([#1653](https://github.com/diillson/chatcli/issues/1653)) ([2b3e4b3](https://github.com/diillson/chatcli/commit/2b3e4b3b6cee49abe15b8abff6b95e989179fe72))

## [1.210.2](https://github.com/diillson/chatcli/compare/v1.210.1...v1.210.2) (2026-09-24)


### Bug Fixes

* **coder:** the required block is a plan, not the model's reasoning; both spellings are read ([#1651](https://github.com/diillson/chatcli/issues/1651)) ([2641087](https://github.com/diillson/chatcli/commit/2641087a617172676345fec44f64f654eb90cb36))

## [1.210.1](https://github.com/diillson/chatcli/compare/v1.210.0...v1.210.1) (2026-09-24)


### Bug Fixes

* **agent:** a describe's subject no longer becomes a tool call, and an empty argv never panics a plugin ([#1649](https://github.com/diillson/chatcli/issues/1649)) ([3359789](https://github.com/diillson/chatcli/commit/33597894b4c850024c5c0dac3dccbcedadc0b87d))

## [1.210.0](https://github.com/diillson/chatcli/compare/v1.209.0...v1.210.0) (2026-09-24)


### Features

* **catalog:** Opus 5.5 and the September model launches, self-healing Claude Code fingerprint, refusals name their category ([#1647](https://github.com/diillson/chatcli/issues/1647)) ([7fb88b2](https://github.com/diillson/chatcli/commit/7fb88b2fcd1c12323cbd6e052a25a6a7a4dd78f7))

## [1.209.0](https://github.com/diillson/chatcli/compare/v1.208.2...v1.209.0) (2026-09-22)


### Features

* **agent:** a refused turn falls back to a sibling model, and skill evolution shows on the dashboard ([#1645](https://github.com/diillson/chatcli/issues/1645)) ([aaa743f](https://github.com/diillson/chatcli/commit/aaa743fc1729f493ee32a4b617e8b7a4ba994fcf))

## [1.208.2](https://github.com/diillson/chatcli/compare/v1.208.1...v1.208.2) (2026-09-22)


### Bug Fixes

* **claudeai:** a refused turn is named and resent instead of ending the coder session ([#1643](https://github.com/diillson/chatcli/issues/1643)) ([131e308](https://github.com/diillson/chatcli/commit/131e308d73370d5586ae71eb242e120cf882364a))

## [1.208.1](https://github.com/diillson/chatcli/compare/v1.208.0...v1.208.1) (2026-09-22)


### Bug Fixes

* **pulsedash:** process windows move on their own and never cover each other ([#1641](https://github.com/diillson/chatcli/issues/1641)) ([ada539b](https://github.com/diillson/chatcli/commit/ada539bb81cc32cc9f3e62607b8268e9404acf6a))

## [1.208.0](https://github.com/diillson/chatcli/compare/v1.207.2...v1.208.0) (2026-09-22)


### Features

* **plugins:** [@dash](https://github.com/dash) tool lets the agent manage and read the live dashboard ([#1638](https://github.com/diillson/chatcli/issues/1638)) ([fed93e9](https://github.com/diillson/chatcli/commit/fed93e9abb14832cdd1cf21f4c25c9df5ccfe808))
* **pulsedash:** essentials on the live dashboard page ([#1639](https://github.com/diillson/chatcli/issues/1639)) ([0f64bf2](https://github.com/diillson/chatcli/commit/0f64bf21a8fcb85fd190c5ab0b8f3b0b93fc116a))
* **pulsedash:** the dashboard in the deck's terminal look ([#1640](https://github.com/diillson/chatcli/issues/1640)) ([57e6eb1](https://github.com/diillson/chatcli/commit/57e6eb11c5b73e723f89c92d7df39da65d732d09))


### Bug Fixes

* **pulsedash:** session card follows the model that serves the next request ([#1636](https://github.com/diillson/chatcli/issues/1636)) ([1937867](https://github.com/diillson/chatcli/commit/1937867e55e05d842bc9f45b6a482c2012180fad))

## [1.207.2](https://github.com/diillson/chatcli/compare/v1.207.1...v1.207.2) (2026-09-21)


### Bug Fixes

* **storage:** prune pulse removes the spool of every process that is gone ([#1634](https://github.com/diillson/chatcli/issues/1634)) ([0fcfdd7](https://github.com/diillson/chatcli/commit/0fcfdd7cdaf36a0cae530d8567dc7d905195b7d6))

## [1.207.1](https://github.com/diillson/chatcli/compare/v1.207.0...v1.207.1) (2026-09-21)


### Bug Fixes

* **pulsedash:** move a whole kind at once and never let cards overlap ([#1632](https://github.com/diillson/chatcli/issues/1632)) ([63d93ce](https://github.com/diillson/chatcli/commit/63d93cefc6100c13228b0791cd06f4f67a8f4229))

## [1.207.0](https://github.com/diillson/chatcli/compare/v1.206.0...v1.207.0) (2026-09-21)


### Features

* **pulsedash:** let nodes be dragged into place on the live dashboard ([#1631](https://github.com/diillson/chatcli/issues/1631)) ([0ad96ad](https://github.com/diillson/chatcli/commit/0ad96ad729cd7c1e280e9e2bfc0efff0a79a6f8e))


### Bug Fixes

* **pulse:** show token usage, cost and context window on the live dashboard ([#1629](https://github.com/diillson/chatcli/issues/1629)) ([e4b3d56](https://github.com/diillson/chatcli/commit/e4b3d56dd0f0cde62a60ae57f40507d13feac41f))

## [1.206.0](https://github.com/diillson/chatcli/compare/v1.205.1...v1.206.0) (2026-09-21)


### Features

* **dash:** add the dash command and wire the run and LLM request taps ([#1620](https://github.com/diillson/chatcli/issues/1620)) ([ddef6f8](https://github.com/diillson/chatcli/commit/ddef6f87fb37f6c9fec0aa3578529c3fb48b72ea))
* **pulse:** add the live telemetry bus and its disk spool ([#1617](https://github.com/diillson/chatcli/issues/1617)) ([78e89d6](https://github.com/diillson/chatcli/commit/78e89d623db388df59d3aa0f9020a2783a54ea13))
* **pulsedash:** add the live telemetry dashboard server and page ([#1619](https://github.com/diillson/chatcli/issues/1619)) ([38e469a](https://github.com/diillson/chatcli/commit/38e469ac1bd177cb577a21128abb1894bf1fdcfd))
* **pulse:** hang each LLM request from the agent that made it ([#1626](https://github.com/diillson/chatcli/issues/1626)) ([4dd924c](https://github.com/diillson/chatcli/commit/4dd924c97bc630093e197b1ae61b517f43469541))
* **pulse:** meter the tokenizer, self-update, release check and OTLP clients ([#1628](https://github.com/diillson/chatcli/issues/1628)) ([8aa1532](https://github.com/diillson/chatcli/commit/8aa15325bc91b3431d19a56bd079d21875bae812))
* **pulse:** report background work on the live dashboard ([#1624](https://github.com/diillson/chatcli/issues/1624)) ([fc98b60](https://github.com/diillson/chatcli/commit/fc98b6001f85556e9553a830e8e8b6f865a992b9))
* **pulse:** report outbound connections on the live dashboard ([#1622](https://github.com/diillson/chatcli/issues/1622)) ([d26d3ff](https://github.com/diillson/chatcli/commit/d26d3ff305e0b01893f3b2583320ac6a9cac364c))
* **pulse:** report the MCP and ACP server surfaces and the scheduler daemon ([#1625](https://github.com/diillson/chatcli/issues/1625)) ([86b12b0](https://github.com/diillson/chatcli/commit/86b12b0963a0b6f3fb57866df850fe3680fa75c4))
* **pulse:** report the seven harness patterns and what each one concluded ([#1623](https://github.com/diillson/chatcli/issues/1623)) ([3657c34](https://github.com/diillson/chatcli/commit/3657c34375e9f6b9caf3d2934bd322581bb043dd))
* **pulse:** report tools, MCP servers, skills and chat turns on the live dashboard ([#1621](https://github.com/diillson/chatcli/issues/1621)) ([d2c2a0f](https://github.com/diillson/chatcli/commit/d2c2a0f102750f4d7a639028244bcc0ce217ed0e))
* **runs:** allow keyed observers on the run registry and the request auditor ([#1618](https://github.com/diillson/chatcli/issues/1618)) ([f8ba536](https://github.com/diillson/chatcli/commit/f8ba5362d94e9aef1c84aae668b677074f059c56))


### Bug Fixes

* **utils:** stream event-stream responses through the logging transport ([#1614](https://github.com/diillson/chatcli/issues/1614)) ([b965d60](https://github.com/diillson/chatcli/commit/b965d6077971779871edb20e997c476f8e0ccd22))

## [1.205.1](https://github.com/diillson/chatcli/compare/v1.205.0...v1.205.1) (2026-09-17)


### Bug Fixes

* **coder:** deliver instructions typed mid-run instead of dropping them ([#1602](https://github.com/diillson/chatcli/issues/1602)) ([37bf54c](https://github.com/diillson/chatcli/commit/37bf54c340fab7bc14bae88be37c89aa8e0a1dc1))

## [1.205.0](https://github.com/diillson/chatcli/compare/v1.204.0...v1.205.0) (2026-09-15)


### Features

* **browser:** visible hand-off for user logins, attach to the user's own Chrome and second-tier verbs ([#1598](https://github.com/diillson/chatcli/issues/1598)) ([988b859](https://github.com/diillson/chatcli/commit/988b8597f71b20ab98b5aa82c3dfa8f85fdd34ce))


### Bug Fixes

* **browser:** report a closed page before reattaching, and a quit browser as its own result ([#1601](https://github.com/diillson/chatcli/issues/1601)) ([1500b8d](https://github.com/diillson/chatcli/commit/1500b8d9a4fdaf051b91eb1fa30d976f71127741))
* **browser:** survive a closed tab, pass Google's automation check and tear the browser down after one-shot runs ([#1600](https://github.com/diillson/chatcli/issues/1600)) ([92e5d08](https://github.com/diillson/chatcli/commit/92e5d084d255f869040a74fbd7cc529d8209f278))

## [1.204.0](https://github.com/diillson/chatcli/compare/v1.203.0...v1.204.0) (2026-09-14)


### Features

* **cost:** attribute every lost prefix to the request region that changed ([#1582](https://github.com/diillson/chatcli/issues/1582)) ([ca5d12c](https://github.com/diillson/chatcli/commit/ca5d12ce6da5c5f411456f8da30fca17c1dd0b99))
* **memory:** cache-shaped extraction request and the memory balance in /cost ([#1580](https://github.com/diillson/chatcli/issues/1580)) ([df2fa77](https://github.com/diillson/chatcli/commit/df2fa776a2b18104ca36c5fea367889e9ad98362))
* **prompts:** bind specific claims to tool evidence in every mode prompt ([#1583](https://github.com/diillson/chatcli/issues/1583)) ([0c91438](https://github.com/diillson/chatcli/commit/0c91438e149748ddde0462fc76102789ed0556b7))
* **skills:** generalize learned skills at authoring time and measure tool use per run ([#1584](https://github.com/diillson/chatcli/issues/1584)) ([e430ae3](https://github.com/diillson/chatcli/commit/e430ae3805e01b556789d651c5b9b798c7c3c4ee))


### Bug Fixes

* **cost:** keep background and worker traffic out of the prefix telemetry and count the orchestrator's own progress ([#1579](https://github.com/diillson/chatcli/issues/1579)) ([9a08e97](https://github.com/diillson/chatcli/commit/9a08e97aadd274623b5d2c686da1e8bf1a81b2ce))

## [1.203.0](https://github.com/diillson/chatcli/compare/v1.202.0...v1.203.0) (2026-09-14)


### Features

* **cache:** refresh the cache entry through long tool calls on every adapter that can ([#1574](https://github.com/diillson/chatcli/issues/1574)) ([9beff76](https://github.com/diillson/chatcli/commit/9beff76980d5c6ae66b7dc777efe117433f0dadf))
* **cost:** persist the prompt-cache telemetry with the session and expose the write/read ratio ([#1575](https://github.com/diillson/chatcli/issues/1575)) ([c5ae4eb](https://github.com/diillson/chatcli/commit/c5ae4eb53f3e8bd16acc4a0e115de307633d6b6e))
* **prompts:** size the reasoning block to the task in every mode prompt ([#1577](https://github.com/diillson/chatcli/issues/1577)) ([4136b44](https://github.com/diillson/chatcli/commit/4136b44d0eb4f52c4c0ae8ee1c9a07f8d7f3f79c))
* **skills:** measure each skill against the baseline of every run ([#1578](https://github.com/diillson/chatcli/issues/1578)) ([4342140](https://github.com/diillson/chatcli/commit/43421406eaa3d470d8397319cacde57b9cdcb0d4))

## [1.202.0](https://github.com/diillson/chatcli/compare/v1.201.0...v1.202.0) (2026-09-13)


### Features

* **agent:** keep the coder system prompt byte-stable across runs ([#1571](https://github.com/diillson/chatcli/issues/1571)) ([825cec0](https://github.com/diillson/chatcli/commit/825cec0b24c06071b532aef16fce1236217f6014))
* **cache:** scope the cache lifetime per tenant and keep Fable entries warm ([#1573](https://github.com/diillson/chatcli/issues/1573)) ([c51ccd6](https://github.com/diillson/chatcli/commit/c51ccd6155c9bfe0adf48b7c3f7117a24670e0ef))
* **cost:** honest cache accounting in /cost and a per-request cache log ([#1572](https://github.com/diillson/chatcli/issues/1572)) ([cdda3c2](https://github.com/diillson/chatcli/commit/cdda3c21c3334e438e601cab4867c699db60a0d2))


### Bug Fixes

* **agent:** stop rewriting the cached prefix on every turn of the coder loop ([#1569](https://github.com/diillson/chatcli/issues/1569)) ([68ef9f7](https://github.com/diillson/chatcli/commit/68ef9f7803c11ed2f9d2e5fcd85bf2f0e75a13e4))

## [1.201.0](https://github.com/diillson/chatcli/compare/v1.200.0...v1.201.0) (2026-09-10)


### Features

* **config:** register the compression knobs in the defaults registry and name them in /config ([#1564](https://github.com/diillson/chatcli/issues/1564)) ([f1c86ce](https://github.com/diillson/chatcli/commit/f1c86ce547cf41caca588f732d043ef8439d3a1a))
* **storage:** inventory and on-demand curation of every local store ([#1566](https://github.com/diillson/chatcli/issues/1566)) ([3113381](https://github.com/diillson/chatcli/commit/3113381f6b8e9195c36912a711815b339d96c8ff))


### Bug Fixes

* **cost:** price Devin turns without a listed rate and bill enterprise cache reads once ([#1562](https://github.com/diillson/chatcli/issues/1562)) ([6813a2c](https://github.com/diillson/chatcli/commit/6813a2cfb2569b36cfd7ee83114a9a53802c2c0e))
* **storage:** complete only what the command still accepts ([#1567](https://github.com/diillson/chatcli/issues/1567)) ([03f2fe8](https://github.com/diillson/chatcli/commit/03f2fe8127d93e22b6f9130cafaaf910c02362db))

## [1.200.0](https://github.com/diillson/chatcli/compare/v1.199.3...v1.200.0) (2026-09-09)


### Features

* **agent:** split the workspace block by lifetime and de-duplicate skills across runs ([#1561](https://github.com/diillson/chatcli/issues/1561)) ([1da7d1f](https://github.com/diillson/chatcli/commit/1da7d1fe7498176eefe07252e100a270d5a648d0))
* **chat:** curate the prefix behind a recovery tool, and cache what is stable ([#1560](https://github.com/diillson/chatcli/issues/1560)) ([f252ea5](https://github.com/diillson/chatcli/commit/f252ea509f99457f73133459f2542aa61e816409))


### Bug Fixes

* **usage:** normalize input token accounting across every provider schema ([#1558](https://github.com/diillson/chatcli/issues/1558)) ([cbec01c](https://github.com/diillson/chatcli/commit/cbec01c0302e0fb9e6390ea405fcf64bd7fb97dd))

## [1.199.3](https://github.com/diillson/chatcli/compare/v1.199.2...v1.199.3) (2026-09-08)


### Bug Fixes

* **devin:** the model listing no longer strips the workspace-trust waiver from turns ([#1555](https://github.com/diillson/chatcli/issues/1555)) ([7d610e5](https://github.com/diillson/chatcli/commit/7d610e5080e82727e156ad16a200c1605cc1599c))

## [1.199.2](https://github.com/diillson/chatcli/compare/v1.199.1...v1.199.2) (2026-09-08)


### Bug Fixes

* **devin:** waive workspace trust so turns keep working on the current CLI ([#1552](https://github.com/diillson/chatcli/issues/1552)) ([872be52](https://github.com/diillson/chatcli/commit/872be52cfe3f86462170c752422234c273672d1d))
* **helm:** stop advertising security updates on releases that carry none ([#1554](https://github.com/diillson/chatcli/issues/1554)) ([a3a1dfb](https://github.com/diillson/chatcli/commit/a3a1dfb26238121623dcd9cd339312a03e40c765))

## [1.199.1](https://github.com/diillson/chatcli/compare/v1.199.0...v1.199.1) (2026-09-08)


### Bug Fixes

* **ui:** the prompt and every palette follow the theme instead of forcing white ([#1550](https://github.com/diillson/chatcli/issues/1550)) ([529151c](https://github.com/diillson/chatcli/commit/529151c89be102729b2de5758dc1de304b4e0952))

## [1.199.0](https://github.com/diillson/chatcli/compare/v1.198.0...v1.199.0) (2026-09-07)


### ⚠ BREAKING CHANGES

* **catalog:** o valor GITHUB_MODELS sai do enum de provider do fallback do CRD Instance (spec.fallback.providers[].name) e do schema do chart Helm. Uma Instance que ainda o liste no fallback passa a ser rejeitada na admissao; em spec.provider o CRD ainda aceita o valor, mas o servidor nao tem mais esse provider. Migre os dois antes do upgrade. As env vars GITHUB_MODELS_MODEL, GITHUB_MODELS_TOKEN, GITHUB_MODELS_MAX_TOKENS e GITHUB_MODELS_API_URL deixam de ter efeito, e /auth login github-models deixa de existir.

### Features

* **catalog:** add GPT-6 Astra and drop retired GitHub Models ([#1547](https://github.com/diillson/chatcli/issues/1547)) ([db6da6f](https://github.com/diillson/chatcli/commit/db6da6fc1d11b5c86011b0b191a67b66fc628131))


### Documentation

* **readme:** document the GitHub Models removal and pin the next version ([#1549](https://github.com/diillson/chatcli/issues/1549)) ([20df89f](https://github.com/diillson/chatcli/commit/20df89f7e496806c3e5e4e4cf1f673f0ae5d7493))

## [1.198.0](https://github.com/diillson/chatcli/compare/v1.197.0...v1.198.0) (2026-09-05)


### Features

* **auth:** the keychain setting starts doing something, on every platform including Windows ([#1532](https://github.com/diillson/chatcli/issues/1532)) ([34a80df](https://github.com/diillson/chatcli/commit/34a80dfcf3adf8738ab7b6c9e3d16ef6261c5b51))
* **deploy:** the chart can configure what the security page says it can, and the CORS setting reaches the server ([#1533](https://github.com/diillson/chatcli/issues/1533)) ([e4d38c0](https://github.com/diillson/chatcli/commit/e4d38c0521562fc8bf1eb969c3432af1f690061e))
* **plugins:** the signing toolchain and quarantine the docs described ([#1529](https://github.com/diillson/chatcli/issues/1529)) ([5abe224](https://github.com/diillson/chatcli/commit/5abe22498996365dd9d92fbe4da371f4d8b84bf6))
* **server:** RS256, mutual TLS, real roles, and an audit trail that names the caller ([#1528](https://github.com/diillson/chatcli/issues/1528)) ([abf6bf6](https://github.com/diillson/chatcli/commit/abf6bf6800bd089c4f5e6a4ba0da0f8cdf670ba2))


### Bug Fixes

* **agent:** the allowlist covers the whole line, and coder test stops being the way around it ([#1531](https://github.com/diillson/chatcli/issues/1531)) ([491efbc](https://github.com/diillson/chatcli/commit/491efbc6d0d0f9907e653b9659ff86cd6d4b5efc))

## [1.197.0](https://github.com/diillson/chatcli/compare/v1.196.1...v1.197.0) (2026-09-05)


### Features

* **agent:** a run under a spending ceiling tells the model how much room is left ([#1514](https://github.com/diillson/chatcli/issues/1514)) ([51f6b22](https://github.com/diillson/chatcli/commit/51f6b22fcd2001048582b151a8169d074c324548))
* **knowledge:** a passage carries where it came from into the index ([#1513](https://github.com/diillson/chatcli/issues/1513)) ([c38b07e](https://github.com/diillson/chatcli/commit/c38b07e80c2ef6e39d187ef9ab60e22712958fc3))
* **llm:** per-turn context as a turn-scoped system message ([#1519](https://github.com/diillson/chatcli/issues/1519)) ([e93768e](https://github.com/diillson/chatcli/commit/e93768e0bb7f1be2e9ef225d568d8b27455fa504))
* **llm:** the OAuth path carries per-turn context like the others ([#1522](https://github.com/diillson/chatcli/issues/1522)) ([326dd35](https://github.com/diillson/chatcli/commit/326dd35bed0414daa5cbbbf76fcdf399f298ad0b))
* **llm:** xAI and MiniMax count their own tokens ([#1515](https://github.com/diillson/chatcli/issues/1515)) ([c20786f](https://github.com/diillson/chatcli/commit/c20786f03bc7b67ee9af4a91ef951c317e16066e))


### Bug Fixes

* **agent:** tool schemas stop travelling once they crowd out the conversation ([#1505](https://github.com/diillson/chatcli/issues/1505)) ([674397e](https://github.com/diillson/chatcli/commit/674397effe5a39cad9d83e9f4d4a7c8f676cf025))
* **cache:** an advisable compaction waits while the prefix cache is warm ([#1506](https://github.com/diillson/chatcli/issues/1506)) ([ebac1eb](https://github.com/diillson/chatcli/commit/ebac1eb490dd51e9d9afcbcfe7409bbd1c4ddea1))
* **cli:** per-run state that is per run, and a seal that counts once stored ([#1521](https://github.com/diillson/chatcli/issues/1521)) ([28b1ebe](https://github.com/diillson/chatcli/commit/28b1ebe78cab7cf88d84b3e4dacb6c6511e70131))
* **cli:** per-turn context follows what the model still reads ([#1520](https://github.com/diillson/chatcli/issues/1520)) ([8be6b7d](https://github.com/diillson/chatcli/commit/8be6b7d69273ef772315d01706efb590caee4189))
* **cli:** reasoning blocks are part of a journaled message identity ([#1516](https://github.com/diillson/chatcli/issues/1516)) ([ab8cf28](https://github.com/diillson/chatcli/commit/ab8cf2890cd4bae11b30413fe85dd74b7be324ce))
* **coder:** a write may not leave the workspace, and the denylist works on macOS ([#1510](https://github.com/diillson/chatcli/issues/1510)) ([d4b822d](https://github.com/diillson/chatcli/commit/d4b822d50476a0fee0bfedc3ba3e2bd3a89baf07))
* **config:** every variable the code reads is visible in /config, enforced by a test ([#1509](https://github.com/diillson/chatcli/issues/1509)) ([4edce44](https://github.com/diillson/chatcli/commit/4edce44a69412eb3ee81478ad658b014fb2cdd76))
* **context:** the per-turn block stops repeating itself into the window ([#1504](https://github.com/diillson/chatcli/issues/1504)) ([1cf4cdf](https://github.com/diillson/chatcli/commit/1cf4cdf33732cb5113d36601e5a24aa479ebcd73))
* **context:** the provider engine reaches Bedrock and can summarize server-side ([#1507](https://github.com/diillson/chatcli/issues/1507)) ([3d9c2c0](https://github.com/diillson/chatcli/commit/3d9c2c0487a0302c6613ce1eca57d305ca23fd75))
* **cost:** the calibration sample measures what the request actually sent ([#1508](https://github.com/diillson/chatcli/issues/1508)) ([287b44d](https://github.com/diillson/chatcli/commit/287b44de560223d227569f1269d9d52af933d063))
* **ctxmgr:** refresh adopts the current segmenter and situating seals ([#1517](https://github.com/diillson/chatcli/issues/1517)) ([cba6a56](https://github.com/diillson/chatcli/commit/cba6a564f337702767319aaca3ea222c709fb6e3))
* **gateway:** an inbound message with no valid signature is refused ([#1511](https://github.com/diillson/chatcli/issues/1511)) ([c4f516a](https://github.com/diillson/chatcli/commit/c4f516a9b03560d9a87dcb91f879be3acc748f41))
* **llm:** a turn-scoped system message goes where the provider accepts it ([#1523](https://github.com/diillson/chatcli/issues/1523)) ([ed0afec](https://github.com/diillson/chatcli/commit/ed0afec66a0faec78cad38acc049c4fa1df8847d))
* **llm:** cache decisions hold for the conversation, thresholds follow the window ([#1526](https://github.com/diillson/chatcli/issues/1526)) ([0366ccf](https://github.com/diillson/chatcli/commit/0366ccf3b588ba1f5127c42a2a73b3eb32e6e318))
* **llm:** reasoning blocks travel back with the turn that produced them ([#1501](https://github.com/diillson/chatcli/issues/1501)) ([19d2aef](https://github.com/diillson/chatcli/commit/19d2aeffe5b3f5706cf596af318800afcaaee815))
* **llm:** the cache breakpoint survives a trailing system message ([#1524](https://github.com/diillson/chatcli/issues/1524)) ([0c66e4d](https://github.com/diillson/chatcli/commit/0c66e4d9152c142081a428642429afa956147727))
* **llm:** the effort a turn asks for reaches the request on every provider ([#1503](https://github.com/diillson/chatcli/issues/1503)) ([46cdfd7](https://github.com/diillson/chatcli/commit/46cdfd71a9a09df6f4ae9273961455c3b9343d44))
* **llm:** the task budget travels, on both providers that read it ([#1525](https://github.com/diillson/chatcli/issues/1525)) ([1239580](https://github.com/diillson/chatcli/commit/1239580a09639f19f738f394c862649b484b9906))
* **server:** refuse to serve an unauthenticated API on a reachable address ([#1512](https://github.com/diillson/chatcli/issues/1512)) ([c1af13a](https://github.com/diillson/chatcli/commit/c1af13a9c181d3ad9cf71bd7649cd747b179bccc))

## [1.196.1](https://github.com/diillson/chatcli/compare/v1.196.0...v1.196.1) (2026-09-04)


### Bug Fixes

* **config:** a reload keeps what the client provided and reaches the servers ([#1500](https://github.com/diillson/chatcli/issues/1500)) ([780f68e](https://github.com/diillson/chatcli/commit/780f68e192ad710a674353afc503654ef238a9d2))
* **config:** environment file discovery for editor-spawned servers and Bedrock profile parity ([#1498](https://github.com/diillson/chatcli/issues/1498)) ([402f8d2](https://github.com/diillson/chatcli/commit/402f8d27973c671fc3e1724914bb17239c8bffbc))

## [1.196.0](https://github.com/diillson/chatcli/compare/v1.195.0...v1.196.0) (2026-09-04)


### Features

* **audit:** record every LLM request on every surface in the audit trail ([#1448](https://github.com/diillson/chatcli/issues/1448)) ([a4a6fac](https://github.com/diillson/chatcli/commit/a4a6fac3c5392d9d50b47419dc5cd88383ee7c75))
* **cache:** explicit Gemini cache resources, storage pricing and auto TTL ([#1451](https://github.com/diillson/chatcli/issues/1451)) ([b719cfa](https://github.com/diillson/chatcli/commit/b719cfabe5fcd8f478823e29fcac39015bf426a7))
* **cache:** rolling conversation breakpoint, extended TTL and cache telemetry across providers ([#1442](https://github.com/diillson/chatcli/issues/1442)) ([4ec16b3](https://github.com/diillson/chatcli/commit/4ec16b31f54b23085d10affb7a9054af1cd716b7))
* **compaction:** session threshold, dedicated summarizer, tool-catalog reserve and repeated-read dedup ([#1445](https://github.com/diillson/chatcli/issues/1445)) ([144e02c](https://github.com/diillson/chatcli/commit/144e02c92cad206b0469b3ef452a77d49a17d08b))
* **config:** organization-managed defaults and locked policies ([#1456](https://github.com/diillson/chatcli/issues/1456)) ([e360582](https://github.com/diillson/chatcli/commit/e360582f7cedb16f8bc3668ba97add5d146c5194))
* **context:** compaction hooks, verbatim-safe levels, summarizer accounting, 1h cache TTL on Bedrock/OpenRouter ([#1460](https://github.com/diillson/chatcli/issues/1460)) ([d1e77cc](https://github.com/diillson/chatcli/commit/d1e77cce1c65017a033f44d35dfc81f0d36d3b8f))
* **context:** incremental re-index with file stamps, /context refresh and /context watch ([#1455](https://github.com/diillson/chatcli/issues/1455)) ([c969c28](https://github.com/diillson/chatcli/commit/c969c28c97d7f5aa4c06d97708812464827d2a7c))
* **context:** live context inspector and learned chars-per-token calibration ([#1443](https://github.com/diillson/chatcli/issues/1443)) ([fa0dfb2](https://github.com/diillson/chatcli/commit/fa0dfb2aa0f90ece0c2b11f73b0562baf8e767fd))
* **context:** persist the token calibrator per state root and route every estimate through it ([#1462](https://github.com/diillson/chatcli/issues/1462)) ([6c22c4b](https://github.com/diillson/chatcli/commit/6c22c4be89b0e86d1310921ede1c87106c5fc909))
* **context:** prefix budget allocator, projected ctx%, /clear conversation semantics ([#1453](https://github.com/diillson/chatcli/issues/1453)) ([445263d](https://github.com/diillson/chatcli/commit/445263dfe4b638901bea159ef2c2109b703dd3ff))
* **gateway:** per-principal store sets under hub isolation ([#1450](https://github.com/diillson/chatcli/issues/1450)) ([6b46d74](https://github.com/diillson/chatcli/commit/6b46d74c34738e80acfeaca6c15624f253c9568b))
* **gateway:** tenant-scoped park and task-graph roots and a per-tenant daily budget ([#1467](https://github.com/diillson/chatcli/issues/1467)) ([7ead7fc](https://github.com/diillson/chatcli/commit/7ead7fc01549aa1799e2bc513d03c6167b55c3f5))
* **knowledge:** opt-in lexical normalization, fact IDF, local embeddings with cost, retrieval budget and citations ([#1465](https://github.com/diillson/chatcli/issues/1465)) ([2a40a7b](https://github.com/diillson/chatcli/commit/2a40a7b10cdc191b994fd66aa08a619b3e5c80e2))
* **memory:** export/import, multi-process merge for profile/topics/projects, recall reasons and project labels ([#1464](https://github.com/diillson/chatcli/issues/1464)) ([a2b9b95](https://github.com/diillson/chatcli/commit/a2b9b9578605ade502ad4b1bea55cbf444c27b92))
* **memory:** pluggable memory provider and context engine through MCP ([#1457](https://github.com/diillson/chatcli/issues/1457)) ([8adc9c5](https://github.com/diillson/chatcli/commit/8adc9c5736d80b14174d26269f11d310dd30a44a))
* **memory:** vector-aware auto-recall with a relevance floor and session-persisted context attachments ([#1447](https://github.com/diillson/chatcli/issues/1447)) ([311cf1a](https://github.com/diillson/chatcli/commit/311cf1a74051e3cba1b3dfe0654dd72a3b9431e8))
* **retention:** expire park and cost snapshots on the session TTL and show every store's policy ([#1449](https://github.com/diillson/chatcli/issues/1449)) ([09a4a6a](https://github.com/diillson/chatcli/commit/09a4a6add401bd7a0ab8abff37683d7f1cd41d8e))
* **retrieval:** rerank stage, corpus weights, structure-aware passages and evidence-based recall ([#1452](https://github.com/diillson/chatcli/issues/1452)) ([41b267b](https://github.com/diillson/chatcli/commit/41b267bbc454345c36fbdd92e0e5a67bcccc2484))
* **security:** encryption at rest for memory, contexts, CCR and costs, key rotation and a hash-chained audit trail ([#1466](https://github.com/diillson/chatcli/issues/1466)) ([442b2e6](https://github.com/diillson/chatcli/commit/442b2e6c5608af3e6dce3155dcd4a14eea28176a))
* **session:** append-only transcript journal and memory flush before compaction ([#1446](https://github.com/diillson/chatcli/issues/1446)) ([0c34ce0](https://github.com/diillson/chatcli/commit/0c34ce0ea3ff50ac0953bf54b499a8463302144f))
* **session:** undo compaction, persisted rewind checkpoints and transcript export/search ([#1461](https://github.com/diillson/chatcli/issues/1461)) ([909f050](https://github.com/diillson/chatcli/commit/909f050b1116d1666bbe7154a440114fc8475036))
* **telemetry:** OpenTelemetry metrics export over OTLP/HTTP and a provider-side context engine ([#1468](https://github.com/diillson/chatcli/issues/1468)) ([6a0e12b](https://github.com/diillson/chatcli/commit/6a0e12be8b84468a679be393c1f1f53bb306e077))
* **tokens:** provider token counting on every surface, exact calibration and budgeted summaries ([#1454](https://github.com/diillson/chatcli/issues/1454)) ([19d57ac](https://github.com/diillson/chatcli/commit/19d57aca2a3cd7c4b6cdbc9cebc9fbd75d679cc3))
* **workspace:** nested AGENTS.md hierarchy with imports, nested watch dirs and legacy source paths ([#1463](https://github.com/diillson/chatcli/issues/1463)) ([607a41c](https://github.com/diillson/chatcli/commit/607a41cf7dcf68dfa76070a465fbe0f573f1e667))


### Bug Fixes

* **agent:** follow the [@model](https://github.com/model) route in delegation and never report an empty worker as success ([#1440](https://github.com/diillson/chatcli/issues/1440)) ([c965332](https://github.com/diillson/chatcli/commit/c96533209a8d857d3a73b92affa551112a1ad4cc))
* **agents:** workers share the orchestrator's compactor, overflow recovery and journal ([#1490](https://github.com/diillson/chatcli/issues/1490)) ([ef08a6b](https://github.com/diillson/chatcli/commit/ef08a6bd5d53da920e7b4fd4c19080c9a3f5c7e1))
* **cache:** provider cache parity — Bedrock system marker TTL, GPT-5.5 retention, cache key on OpenAI-compatible upstreams, OpenRouter marker cap ([#1479](https://github.com/diillson/chatcli/issues/1479)) ([1545c42](https://github.com/diillson/chatcli/commit/1545c42ed4d0c25bd9355e1014a53be6d5ab920a))
* **claudeai:** surface SSE error events and decode br/zstd responses ([#1458](https://github.com/diillson/chatcli/issues/1458)) ([edc1148](https://github.com/diillson/chatcli/commit/edc11485d399c23de4a67ace0d521bdf119236a2))
* **config:** registry, reload and surface truth — missing defaults, reloadable variables, /config memory rows, /help lines, completer entries, sections hint from the router, dead code ([#1494](https://github.com/diillson/chatcli/issues/1494)) ([64a50d5](https://github.com/diillson/chatcli/commit/64a50d5efdfdfbc7b99935cd504896a6ae524d0a))
* **context:** byte-stable system prompt with per-turn context as a flagged user message, stable cache key, frozen prefix ratio ([#1470](https://github.com/diillson/chatcli/issues/1470)) ([136526d](https://github.com/diillson/chatcli/commit/136526d74a0301457bd9205f79e6696c75bd645f))
* **context:** cache-stable prompt prefix, reversible guided compact and fsync durability ([#1438](https://github.com/diillson/chatcli/issues/1438)) ([339cd79](https://github.com/diillson/chatcli/commit/339cd796cd4c6c4a9af7f5456f1e98810974a0ae))
* **context:** close the P0 gaps of the second context audit ([#1459](https://github.com/diillson/chatcli/issues/1459)) ([a026988](https://github.com/diillson/chatcli/commit/a026988d37da265c98f5f045da7e455d23c855f4))
* **context:** mirror provider context edits locally — stub cleared tool results, skip calibration, note the rebuild, surface freed tokens ([#1483](https://github.com/diillson/chatcli/issues/1483)) ([cd30482](https://github.com/diillson/chatcli/commit/cd30482b6218a81ea376a1e999be2075a825b5c1))
* **context:** recover from context overflow on chat, RPC, one-shot and MoA; classify every provider's overflow body; per-session recovery budgets ([#1477](https://github.com/diillson/chatcli/issues/1477)) ([fd84ffe](https://github.com/diillson/chatcli/commit/fd84ffeead5b4a3c7e03c3d67eb5558505e9358f))
* **context:** single context estimate and window-scaled retrieval budget ([#1485](https://github.com/diillson/chatcli/issues/1485)) ([0d00f9c](https://github.com/diillson/chatcli/commit/0d00f9c42a6522ca7a5dcae6a3f7aa36cdc943f0))
* **context:** verbatim results survive pairing, verbatim cap for convergence, skipped-compaction bookkeeping, shared restore helper ([#1472](https://github.com/diillson/chatcli/issues/1472)) ([821638c](https://github.com/diillson/chatcli/commit/821638c6d9246e88f170b28d89c5219f25d55368))
* **cost:** attribute usage to the call that produced it — summarizer, memory worker, streaming, Gemini thinking, provider resets ([#1473](https://github.com/diillson/chatcli/issues/1473)) ([fc96fa9](https://github.com/diillson/chatcli/commit/fc96fa94761c04541a79035e6808fa21de7b2909))
* **cost:** cache telemetry truth — subset-schema total misses, per-provider first and hit ratio, expected rebuilds on every prefix change, Bedrock TTL as sent ([#1481](https://github.com/diillson/chatcli/issues/1481)) ([a11449d](https://github.com/diillson/chatcli/commit/a11449d51ef02bfe49ef9d20a0839ac5ba1ba9ed))
* **cost:** long-context tiers per call, Amazon Nova rows, Copilot as a subscription ([#1491](https://github.com/diillson/chatcli/issues/1491)) ([ca39638](https://github.com/diillson/chatcli/commit/ca39638586a469dde6ad9371652b0b3bc6aa0367))
* **cost:** reset clears every aggregate, daily-aware budget notices, summarizer cache keyed by env, locked audit path fails closed ([#1488](https://github.com/diillson/chatcli/issues/1488)) ([c4e8103](https://github.com/diillson/chatcli/commit/c4e810315902bbbbec7773fc8d79738cdb380fb7))
* **cost:** telemetry semconv and opt-in session series, embedding and daily-budget metrics, CSV export, spend finalized on every surface, park on hard stop ([#1496](https://github.com/diillson/chatcli/issues/1496)) ([78106ac](https://github.com/diillson/chatcli/commit/78106acbdebb3fea670b7c45713788b0d60862dd))
* **gateway:** swap every per-conversation state with the tenant, guard the base memory worker, tag external memory calls, keep the workspace on queued segments ([#1474](https://github.com/diillson/chatcli/issues/1474)) ([42695ff](https://github.com/diillson/chatcli/commit/42695ffb97007e4c762c82893572193760a21dc2))
* **knowledge:** batched, single-flight embedding with skip-and-continue; binary/minified skip; passage hard cap; partial upsert persistence; rune-safe cuts ([#1478](https://github.com/diillson/chatcli/issues/1478)) ([c5946f2](https://github.com/diillson/chatcli/commit/c5946f2179089b7cef5b105527e206b7a25c245e))
* **knowledge:** hybrid retrieval as a vector-BM25 union fused by RRF, query embedded once per turn, system-only tagged reranker ([#1486](https://github.com/diillson/chatcli/issues/1486)) ([381bfdd](https://github.com/diillson/chatcli/commit/381bfddafab0665848939384fd55f1f2272798a8))
* **memory:** cross-process lock around every merge-and-write of the shared stores ([#1489](https://github.com/diillson/chatcli/issues/1489)) ([0b3ae15](https://github.com/diillson/chatcli/commit/0b3ae1540833dfc9fb483067525b8511b2fac0ff))
* **memory:** drain the queued backlog at boot and on every tick, bounded shutdown wait, exit-tail queueing, race-free watermark ([#1480](https://github.com/diillson/chatcli/issues/1480)) ([b156159](https://github.com/diillson/chatcli/commit/b156159b3cf875700561fa88b24e258f744c0e03))
* **memory:** fence recalled and retrieved text as data, keep injected blocks out of extraction and search, sanitize and validate stored facts ([#1482](https://github.com/diillson/chatcli/issues/1482)) ([a95c760](https://github.com/diillson/chatcli/commit/a95c7609e4dbe3941ff96a65e3c38aaa3ba28060))
* **memory:** hygiene batch — rune-safe cuts, test-only helpers out of production, CCR skip surfaced, coder read line cap, transcript cap and plaintext notice, isolation refusal, external-only memory provider, worktree-aware projects ([#1495](https://github.com/diillson/chatcli/issues/1495)) ([75b8f98](https://github.com/diillson/chatcli/commit/75b8f98201fed6b9db3cf72135271b905bcb81d1))
* **memory:** lock sealed stores read-only when the key is missing, keep daily notes plain, seal and redact the pending queue ([#1469](https://github.com/diillson/chatcli/issues/1469)) ([8065549](https://github.com/diillson/chatcli/commit/80655498e09494d270c1b9789fbffa79f432042f))
* **security:** at-rest v2 — payloads bound to their store and tenant, passphrases stretched, fsync on reseal, 16-byte tenant digest, 0700 dirs ([#1493](https://github.com/diillson/chatcli/issues/1493)) ([47a3f50](https://github.com/diillson/chatcli/commit/47a3f50702de3557b71f78a3c5e2cefeb99ea328))
* **security:** encrypt session stores at rest and redact secrets on the LLM path ([#1441](https://github.com/diillson/chatcli/issues/1441)) ([a90e35b](https://github.com/diillson/chatcli/commit/a90e35b7d997ef41db5cb742cc1d931cf7fe3b71))
* **security:** never hand ChatCLI's own secrets to MCP servers and executable plugins ([#1475](https://github.com/diillson/chatcli/issues/1475)) ([495a713](https://github.com/diillson/chatcli/commit/495a713496ce0db640cbacc78666e5edb123330e))
* **security:** persisted-data hygiene — strict-policy redaction on every store, sealed REPL history, missing secret shapes, periodic tenant retention ([#1484](https://github.com/diillson/chatcli/issues/1484)) ([ab1f286](https://github.com/diillson/chatcli/commit/ab1f286336f43e00b8adbf6396876ec65d64c012))
* **security:** share one locked, rotating, sealable audit chain across the REPL, gateway and gRPC server ([#1476](https://github.com/diillson/chatcli/issues/1476)) ([39c469d](https://github.com/diillson/chatcli/commit/39c469da93b67e75e4af724cf4e211948b0e1e95))
* **session:** exact schema gate, fork on its own journal with attachments, cost and CCR references, atomic state writes ([#1487](https://github.com/diillson/chatcli/issues/1487)) ([b3a5110](https://github.com/diillson/chatcli/commit/b3a51102964efa2fd1902994a6e3892bfac3126d))
* **session:** journal integrity — full-prefix hash scan, tool-call-aware hashes, torn-line tolerance, no tail dedup ([#1471](https://github.com/diillson/chatcli/issues/1471)) ([d52634f](https://github.com/diillson/chatcli/commit/d52634fee88d9c37b35c2d962a69f9e2cfbcf1d6))
* **ui:** footer shows used context apart from the answer reserve ([#1497](https://github.com/diillson/chatcli/issues/1497)) ([14df167](https://github.com/diillson/chatcli/commit/14df167e251f8ea3e783e5c6c2e175f5e26f7116))
* **workspace:** instruction-file parity — import boundary and per-file cap, global always merged, local and override files, .claude/rules, watched-dir cap with .gitignore ([#1492](https://github.com/diillson/chatcli/issues/1492)) ([f75aaf1](https://github.com/diillson/chatcli/commit/f75aaf1f746cd7b851ce5ee441c8e475be546471))

## [1.195.0](https://github.com/diillson/chatcli/compare/v1.194.0...v1.195.0) (2026-09-02)


### Features

* **devin:** list the models the account can invoke via the Devin CLI ([#1435](https://github.com/diillson/chatcli/issues/1435)) ([09d5b06](https://github.com/diillson/chatcli/commit/09d5b067552620ea7d3ffab295563c37dbf5f405))


### Bug Fixes

* **chat:** count cached input tokens in the ctx% footer ([#1436](https://github.com/diillson/chatcli/issues/1436)) ([aece465](https://github.com/diillson/chatcli/commit/aece4650935094ff542f846b5b016591f1819e4f))

## [1.194.0](https://github.com/diillson/chatcli/compare/v1.193.1...v1.194.0) (2026-09-02)


### Features

* **models:** refresh provider catalogs for September 2026 ([#1432](https://github.com/diillson/chatcli/issues/1432)) ([6ddadf0](https://github.com/diillson/chatcli/commit/6ddadf0a691ad3cf3e53ce2269e1c4b8f1080b2a))


### Bug Fixes

* **operator:** pin libexpat 2.8.4-r0 in the runtime image to clear CVE-2026-66046, CVE-2026-76641, CVE-2026-76956 and CVE-2026-76957 ([#1433](https://github.com/diillson/chatcli/issues/1433)) ([5c474ba](https://github.com/diillson/chatcli/commit/5c474ba13f39e8d0b228dde3635605be1acd5a9c))

## [1.193.1](https://github.com/diillson/chatcli/compare/v1.193.0...v1.193.1) (2026-08-31)


### Bug Fixes

* **coder:** bound shadow-git checkpoints with root guard, deadline and circuit breaker ([#1429](https://github.com/diillson/chatcli/issues/1429)) ([9ca51d5](https://github.com/diillson/chatcli/commit/9ca51d5c3cb5a0e6be4315bddb76d166539f0a08))


### Performance Improvements

* **coder:** make post-edit diagnostics non-blocking with background LSP warm-up ([#1431](https://github.com/diillson/chatcli/issues/1431)) ([45be17a](https://github.com/diillson/chatcli/commit/45be17a901eeae99c109b60c7de90a40b57b53fa))

## [1.193.0](https://github.com/diillson/chatcli/compare/v1.192.0...v1.193.0) (2026-08-30)


### Features

* **quality:** route high-complexity auto plan-first to [@taskgraph](https://github.com/taskgraph) ([#1414](https://github.com/diillson/chatcli/issues/1414)) ([57ea1d5](https://github.com/diillson/chatcli/commit/57ea1d5d21deb274716f544c38970261005e9812))
* **taskgraph:** [@taskgraph](https://github.com/taskgraph) DAG orchestrator with executor-reviewer separation ([#1409](https://github.com/diillson/chatcli/issues/1409)) ([f82ad60](https://github.com/diillson/chatcli/commit/f82ad60b6810c9288d909ae69a62746c1cde29fc))
* **taskgraph:** live browser dashboard for graph runs ([#1411](https://github.com/diillson/chatcli/issues/1411)) ([87bc987](https://github.com/diillson/chatcli/commit/87bc9877aea622cc6dc976a6b2429b06a5819a2e))
* **workers:** capability parity — plugin grants, per-task skills, learning digest ([#1413](https://github.com/diillson/chatcli/issues/1413)) ([b3da359](https://github.com/diillson/chatcli/commit/b3da359ad94ad2ae861aca7e33b1893a40ad3ac0))


### Bug Fixes

* **taskgraph:** field-test hardening — plan-first deferral, prompt-safe streaming, plan-from-file ([#1412](https://github.com/diillson/chatcli/issues/1412)) ([6957c36](https://github.com/diillson/chatcli/commit/6957c3602770a9b98549f550d5018802b420cb42))

## [1.192.0](https://github.com/diillson/chatcli/compare/v1.191.0...v1.192.0) (2026-08-29)


### Features

* **agent:** doom-loop guard for identical repeated successful tool calls ([#1399](https://github.com/diillson/chatcli/issues/1399)) ([407d3a4](https://github.com/diillson/chatcli/commit/407d3a4d53eb7469fd52de8c792c60980bc8bf10))
* **browser:** [@browser](https://github.com/browser) — Chrome real via DevTools protocol, zero deps novas ([#1397](https://github.com/diillson/chatcli/issues/1397)) ([0301946](https://github.com/diillson/chatcli/commit/0301946d269f55fb4d6da0ca88ea6b50f6f1268f))
* **coder:** outline e map — orientação estrutural sem ler arquivos inteiros ([#1400](https://github.com/diillson/chatcli/issues/1400)) ([41fad0a](https://github.com/diillson/chatcli/commit/41fad0afa52b1cb2c77c717daded513a7eb94b1f))
* **coder:** post-edit diagnostics injected into the tool result ([#1396](https://github.com/diillson/chatcli/issues/1396)) ([9fe3526](https://github.com/diillson/chatcli/commit/9fe3526a7f623ec53fbfecb70192154b45a18028))
* **coder:** sandbox opt-in de exec no OS — macOS, Linux, degrade nos demais ([#1404](https://github.com/diillson/chatcli/issues/1404)) ([59ea1b9](https://github.com/diillson/chatcli/commit/59ea1b99ad9e9920ae7d8c0af8535bdb35048d19))
* **coder:** shadow-git checkpoints with automatic snapshots and restore ([#1403](https://github.com/diillson/chatcli/issues/1403)) ([6927b13](https://github.com/diillson/chatcli/commit/6927b1365ffd3a9008964f92079c7a5c35344a07))
* **forge:** [@forge](https://github.com/forge) — PRs, issues e CI via gh/glab autenticados ([#1398](https://github.com/diillson/chatcli/issues/1398)) ([89413c6](https://github.com/diillson/chatcli/commit/89413c63d6a6deb38ade823dfa6e6cc4401c46aa))
* **proc:** interactive pseudo-terminal sessions with stdin driving ([#1401](https://github.com/diillson/chatcli/issues/1401)) ([7de0eb4](https://github.com/diillson/chatcli/commit/7de0eb48bc1ad1673c4727d0686650b5ac4af84a))
* **skills:** activation and memory parity across every surface + parser describe-leak fix ([#1395](https://github.com/diillson/chatcli/issues/1395)) ([ff1bc22](https://github.com/diillson/chatcli/commit/ff1bc22a87f8b7dd4ea9e65abf03ab932f8b07bd))
* **view:** [@view](https://github.com/view) — o agente enxerga imagens locais no meio da tarefa ([#1402](https://github.com/diillson/chatcli/issues/1402)) ([700115a](https://github.com/diillson/chatcli/commit/700115a5eeb77124c4631d5b90573da0ca86fe44))


### Bug Fixes

* **tools:** [@tools](https://github.com/tools) describe now renders @browser/@forge/[@view](https://github.com/view) subcommands ([#1408](https://github.com/diillson/chatcli/issues/1408)) ([5333de4](https://github.com/diillson/chatcli/commit/5333de4096fb2c54ac2b4a0456e27d5a1a0d2a5a))
* **tools:** honor flattened --flag args in @browser/@forge/[@view](https://github.com/view) parsers ([#1407](https://github.com/diillson/chatcli/issues/1407)) ([f0d3ac4](https://github.com/diillson/chatcli/commit/f0d3ac463abdaf66fe7c7e7b7e691c4c379e376b))

## [1.191.0](https://github.com/diillson/chatcli/compare/v1.190.1...v1.191.0) (2026-08-27)


### Features

* **update:** one-shot chatcli update subcommand for scripts and automation ([#1393](https://github.com/diillson/chatcli/issues/1393)) ([d336a4a](https://github.com/diillson/chatcli/commit/d336a4a480b47d46637cff9619c52fb841a44efb))

## [1.190.1](https://github.com/diillson/chatcli/compare/v1.190.0...v1.190.1) (2026-08-27)


### Bug Fixes

* **update:** drop imaging replace that broke go install and add release-binary fallback ([#1391](https://github.com/diillson/chatcli/issues/1391)) ([296bb66](https://github.com/diillson/chatcli/commit/296bb66d8b747e1055f09bfd6951214ad7d516ad))

## [1.190.0](https://github.com/diillson/chatcli/compare/v1.189.1...v1.190.0) (2026-08-27)


### Features

* **zai:** first-class GLM Coding Plan support and custom endpoint routing fix ([#1389](https://github.com/diillson/chatcli/issues/1389)) ([898bdbb](https://github.com/diillson/chatcli/commit/898bdbb3548373cfe4d57cafa6396cbd48eaffba))

## [1.189.1](https://github.com/diillson/chatcli/compare/v1.189.0...v1.189.1) (2026-08-27)


### Bug Fixes

* **security:** zero image CVEs, GLM-5.3 catalog, /update pinned to detected release ([#1387](https://github.com/diillson/chatcli/issues/1387)) ([aa772a3](https://github.com/diillson/chatcli/commit/aa772a393e753a14bc5b919ea6eef367acd795bf))

## [1.189.0](https://github.com/diillson/chatcli/compare/v1.188.0...v1.189.0) (2026-08-24)


### Features

* **cost:** real usage across all providers, /cost subcommands, budget gates and session persistence ([#1385](https://github.com/diillson/chatcli/issues/1385)) ([e47e944](https://github.com/diillson/chatcli/commit/e47e944e44cfbd881540d9d82505659f43377f15))

## [1.188.0](https://github.com/diillson/chatcli/compare/v1.187.1...v1.188.0) (2026-08-18)


### Features

* **agent:** add [@embed](https://github.com/embed) tool for semantic text operations ([#1366](https://github.com/diillson/chatcli/issues/1366)) ([d0f5006](https://github.com/diillson/chatcli/commit/d0f5006758b5f231f356d017dedd3a1f60122a47))
* **models:** refresh image and embedding catalogs for Aug 2026 ([#1363](https://github.com/diillson/chatcli/issues/1363)) ([9c4be6b](https://github.com/diillson/chatcli/commit/9c4be6b6bc085dc46798605d3f21945d9b43ebd9))

## [1.187.1](https://github.com/diillson/chatcli/compare/v1.187.0...v1.187.1) (2026-08-16)


### Bug Fixes

* **commands:** resolve slash token when piped stdin follows the invocation ([#1359](https://github.com/diillson/chatcli/issues/1359)) ([7cba266](https://github.com/diillson/chatcli/commit/7cba2661e81b9cd387c2818de11bea44422b9700))

## [1.187.0](https://github.com/diillson/chatcli/compare/v1.186.1...v1.187.0) (2026-08-16)


### Features

* **models:** refresh provider catalogs and add Bedrock Mantle-to-runtime fallback ([#1343](https://github.com/diillson/chatcli/issues/1343)) ([674865a](https://github.com/diillson/chatcli/commit/674865a094ff4834416b4a35186cf23837c18ad6))


### Bug Fixes

* **deps:** batch bump AWS SDK, x libraries and protobuf across both modules ([#1358](https://github.com/diillson/chatcli/issues/1358)) ([8db64b2](https://github.com/diillson/chatcli/commit/8db64b27ac90c3282f703d5fccb669207463a94b))

## [1.186.1](https://github.com/diillson/chatcli/compare/v1.186.0...v1.186.1) (2026-08-15)


### Bug Fixes

* **agents:** stop the loose-code guard from swallowing valid agent_call dispatches ([#1338](https://github.com/diillson/chatcli/issues/1338)) ([d7e0bbc](https://github.com/diillson/chatcli/commit/d7e0bbc8d3b78861560899437c5d5c4ed79a1fa4))

## [1.186.0](https://github.com/diillson/chatcli/compare/v1.185.0...v1.186.0) (2026-08-15)


### Features

* **agents:** squad worker context navigation, recall and policy parity ([#1335](https://github.com/diillson/chatcli/issues/1335)) ([6dfbf05](https://github.com/diillson/chatcli/commit/6dfbf0509679dd0807665ac07a3744ffdd91dcd4))

## [1.185.0](https://github.com/diillson/chatcli/compare/v1.184.0...v1.185.0) (2026-08-13)


### Features

* **commands:** auto-route coder-mode slash commands from chat to a coder one-shot run ([#1333](https://github.com/diillson/chatcli/issues/1333)) ([6941165](https://github.com/diillson/chatcli/commit/6941165aff14d45d49d979c38d02190d4b6eca37))

## [1.184.0](https://github.com/diillson/chatcli/compare/v1.183.0...v1.184.0) (2026-08-13)


### Features

* **commands:** interop matrix v2 — Codex, Gemini, Qwen, Cursor, Windsurf, opencode and Copilot ([#1331](https://github.com/diillson/chatcli/issues/1331)) ([abc6ae6](https://github.com/diillson/chatcli/commit/abc6ae69d4ad2c11157de7ff057c78a6187fa651))
* **commands:** universal slash-command templates across every surface ([#1328](https://github.com/diillson/chatcli/issues/1328)) ([42632c5](https://github.com/diillson/chatcli/commit/42632c5313c1690bb56c6521521167906bf2aaef))


### Bug Fixes

* **commands:** tolerate real-world frontmatter, surface skipped files, refresh ACP command list mid-session ([#1330](https://github.com/diillson/chatcli/issues/1330)) ([da4d8d7](https://github.com/diillson/chatcli/commit/da4d8d7ca381e1d4534489638774abca328d8822))

## [1.183.0](https://github.com/diillson/chatcli/compare/v1.182.1...v1.183.0) (2026-08-11)


### Features

* **memory:** make cross-session memory visible and recallable from turn one ([#1326](https://github.com/diillson/chatcli/issues/1326)) ([4b28f65](https://github.com/diillson/chatcli/commit/4b28f65cc73feb7101b7d327b4d01d44fdacd629))

## [1.182.1](https://github.com/diillson/chatcli/compare/v1.182.0...v1.182.1) (2026-08-10)


### Bug Fixes

* **memory:** graph expansion line in the auto-recall block ([#1324](https://github.com/diillson/chatcli/issues/1324)) ([78eafc0](https://github.com/diillson/chatcli/commit/78eafc07ddcf6ac0987a690bcb7ef819c10d6d8a))

## [1.182.0](https://github.com/diillson/chatcli/compare/v1.181.3...v1.182.0) (2026-08-10)


### Features

* **context:** leaner context window across chat and coder modes ([#1321](https://github.com/diillson/chatcli/issues/1321)) ([08eaf0d](https://github.com/diillson/chatcli/commit/08eaf0d95f88cd673eb2622fda9c7dfa80524e95))
* **memory:** persisted knowledge graph participating in recall ([#1322](https://github.com/diillson/chatcli/issues/1322)) ([832e625](https://github.com/diillson/chatcli/commit/832e625bdc860d706f55ce1de1d39ffc1fa93050))

## [1.181.3](https://github.com/diillson/chatcli/compare/v1.181.2...v1.181.3) (2026-08-07)


### Bug Fixes

* **agent:** recover ACP/MCP turns from dead OAuth tokens, orphaned parks and stdin contention ([#1311](https://github.com/diillson/chatcli/issues/1311)) ([1ddcbea](https://github.com/diillson/chatcli/commit/1ddcbead3bee4c7c44b15fa73286d25ed7897f94))

## [1.181.2](https://github.com/diillson/chatcli/compare/v1.181.1...v1.181.2) (2026-08-07)


### Bug Fixes

* **mcp:** explain the browser-session failure and give the OAuth callback a real page ([#1309](https://github.com/diillson/chatcli/issues/1309)) ([16498f2](https://github.com/diillson/chatcli/commit/16498f2ce5c830f315f72a14cdb46a6d0cbf3073))

## [1.181.1](https://github.com/diillson/chatcli/compare/v1.181.0...v1.181.1) (2026-08-06)


### Bug Fixes

* **acp:** bound the permission dialog wait and raise the default to ten minutes ([#1307](https://github.com/diillson/chatcli/issues/1307)) ([49d8b20](https://github.com/diillson/chatcli/commit/49d8b20d9a60b32f8f194cea601ca8ffdbc8ad52))
* **mcp:** always register a fresh OAuth client when the server supports dynamic registration ([#1308](https://github.com/diillson/chatcli/issues/1308)) ([37e8eeb](https://github.com/diillson/chatcli/commit/37e8eeb43299b4f615e6c8902b5956b273566f0c))
* **mcp:** bound permission elicitation wait so unanswered dialogs cannot hang the run ([#1305](https://github.com/diillson/chatcli/issues/1305)) ([ec9761d](https://github.com/diillson/chatcli/commit/ec9761df82c38bc8946663f21f8e1198e0c43c01))

## [1.181.0](https://github.com/diillson/chatcli/compare/v1.180.0...v1.181.0) (2026-08-06)


### Features

* **acp:** terminal parity in client permission dialogs and session policy automode ([c693e18](https://github.com/diillson/chatcli/commit/c693e18ec5079a0b28397e4739703e10a60d328d))

## [1.180.0](https://github.com/diillson/chatcli/compare/v1.179.0...v1.180.0) (2026-08-05)


### Features

* **cli:** tool subcommand runs built-in tools directly without an LLM turn ([#1302](https://github.com/diillson/chatcli/issues/1302)) ([6380a3f](https://github.com/diillson/chatcli/commit/6380a3fc2c603005c775a144a5a5c829dd54bb1e))
* **security:** route unattended ask policy through client permission dialogs ([#1300](https://github.com/diillson/chatcli/issues/1300)) ([076a451](https://github.com/diillson/chatcli/commit/076a45172cecab72a46b6d1e91d4e288d099887d))

## [1.179.0](https://github.com/diillson/chatcli/compare/v1.178.0...v1.179.0) (2026-08-04)


### Features

* **catalog:** add Kimi K3 to the Moonshot catalog with its own pricing tier ([#1298](https://github.com/diillson/chatcli/issues/1298)) ([c3f0b4b](https://github.com/diillson/chatcli/commit/c3f0b4b7bc9959ddc38a5d50c32c1f253ed43f20))
* **catalog:** refresh Devin CLI model roster ([#1296](https://github.com/diillson/chatcli/issues/1296)) ([9ab095c](https://github.com/diillson/chatcli/commit/9ab095c6a53b64f272de7b65f570f2c7e9844584))
* **session:** cross-surface session continuity for REPL, ACP, MCP and gateway ([#1295](https://github.com/diillson/chatcli/issues/1295)) ([c3d6580](https://github.com/diillson/chatcli/commit/c3d6580cc6c803e344b4e7c9c5167d483a6a832b))

## [1.178.0](https://github.com/diillson/chatcli/compare/v1.177.0...v1.178.0) (2026-08-03)


### Features

* **agent:** live type-ahead preview while the coder spinner runs ([#1293](https://github.com/diillson/chatcli/issues/1293)) ([54b8dfc](https://github.com/diillson/chatcli/commit/54b8dfc3aea66a5fb0ce793584709724f54afd19))


### Bug Fixes

* **agent:** keep the orchestrator in the squad flow and make dispatch progress live ([#1291](https://github.com/diillson/chatcli/issues/1291)) ([5e28d04](https://github.com/diillson/chatcli/commit/5e28d042626988719f0c456c9a05ceecb1c5a463))
* **agent:** render the turn-spinner type-ahead preview below the line ([#1294](https://github.com/diillson/chatcli/issues/1294)) ([e3ea691](https://github.com/diillson/chatcli/commit/e3ea691e7a386e88c1c9792ef4c00aaee441e27b))

## [1.177.0](https://github.com/diillson/chatcli/compare/v1.176.0...v1.177.0) (2026-08-03)


### Features

* **agent:** cross-process /agents via hub, mid-run side commands and skills in headless runs ([#1290](https://github.com/diillson/chatcli/issues/1290)) ([7079797](https://github.com/diillson/chatcli/commit/7079797812620ca6b7837d891cd79617685370ec))


### Bug Fixes

* **agent:** resolve model inherit hint to the session model in squad dispatch ([#1288](https://github.com/diillson/chatcli/issues/1288)) ([952b46b](https://github.com/diillson/chatcli/commit/952b46b92fbb97492b93e4b1fc142088ef576e4b))

## [1.176.0](https://github.com/diillson/chatcli/compare/v1.175.0...v1.176.0) (2026-08-03)


### Features

* **agent:** agent squad with live run registry, work board, squad mail and autonomous delivery playbook ([793cd44](https://github.com/diillson/chatcli/commit/793cd447af4517e3c113018e97403309fc9af100))

## [1.175.0](https://github.com/diillson/chatcli/compare/v1.174.0...v1.175.0) (2026-07-30)


### Features

* **cli:** default to coder mode guidance and scrub Devin reply sentinels ([d36623a](https://github.com/diillson/chatcli/commit/d36623a56b01763176b1edfcbc06367a4d2c425b))

## [1.174.0](https://github.com/diillson/chatcli/compare/v1.173.0...v1.174.0) (2026-07-30)


### Features

* **cli:** announce new release at boot and resolve Devin CLI from known install dirs ([15f8981](https://github.com/diillson/chatcli/commit/15f89817bf215119a798cbe40f087062e43fa785))

## [1.173.0](https://github.com/diillson/chatcli/compare/v1.172.0...v1.173.0) (2026-07-30)


### Features

* **acp:** structured session updates, slash commands and IDE permission dialogs ([#1269](https://github.com/diillson/chatcli/issues/1269)) ([729c740](https://github.com/diillson/chatcli/commit/729c740c53414fa3b5d9ea182b85004f0338c415))


### Bug Fixes

* **cli:** complete /update check and close completer and palette gaps ([#1271](https://github.com/diillson/chatcli/issues/1271)) ([373949e](https://github.com/diillson/chatcli/commit/373949eece258d11a6b750c708b1c5cf7c6f6b43))

## [1.172.0](https://github.com/diillson/chatcli/compare/v1.171.0...v1.172.0) (2026-07-28)


### Features

* **update:** announce new releases in-session and revamp version UX ([#1267](https://github.com/diillson/chatcli/issues/1267)) ([a9da50a](https://github.com/diillson/chatcli/commit/a9da50aa7eaebb6469bf08a73ffbbbbb5dd617b9))

## [1.171.0](https://github.com/diillson/chatcli/compare/v1.170.1...v1.171.0) (2026-07-27)


### Features

* **providers:** list all gateway models when endpoint URL is customized ([#1265](https://github.com/diillson/chatcli/issues/1265)) ([406024d](https://github.com/diillson/chatcli/commit/406024d6ee51a794f965a65783907058fc9c7d5b))

## [1.170.1](https://github.com/diillson/chatcli/compare/v1.170.0...v1.170.1) (2026-07-27)


### Bug Fixes

* Bedrock schema override conflicts and provider env reload with /config --reload alias ([#1263](https://github.com/diillson/chatcli/issues/1263)) ([59ad49c](https://github.com/diillson/chatcli/commit/59ad49cfdde10794528f20c7207556d6872d5da1))

## [1.170.0](https://github.com/diillson/chatcli/compare/v1.169.5...v1.170.0) (2026-07-24)


### Features

* **models:** add Claude Opus 5 to the Anthropic, Bedrock and OpenRouter catalogs ([#1244](https://github.com/diillson/chatcli/issues/1244)) ([2c5a453](https://github.com/diillson/chatcli/commit/2c5a453329bda124d905265344cee0bfa6098ec7))
* **update:** channel-aware auto-update with /update command and staged background mode ([#1242](https://github.com/diillson/chatcli/issues/1242)) ([9d21544](https://github.com/diillson/chatcli/commit/9d2154481957915db6b4c1a21430eb4b34e3dece))

## [1.169.5](https://github.com/diillson/chatcli/compare/v1.169.4...v1.169.5) (2026-07-23)


### Bug Fixes

* **cli:** resolve provider model at boot for every provider and refresh Gemini and xAI catalogs ([#1240](https://github.com/diillson/chatcli/issues/1240)) ([5841198](https://github.com/diillson/chatcli/commit/58411982e414c677dd33f3d946b89ae16c28de62))

## [1.169.4](https://github.com/diillson/chatcli/compare/v1.169.3...v1.169.4) (2026-07-23)


### Bug Fixes

* **bedrock:** catalog-aware max tokens in all dispatch families and application inference profile resolution ([#1238](https://github.com/diillson/chatcli/issues/1238)) ([0cd0f26](https://github.com/diillson/chatcli/commit/0cd0f26e3fc1c1c02868e4f43289ef4503c38e3c))

## [1.169.3](https://github.com/diillson/chatcli/compare/v1.169.2...v1.169.3) (2026-07-23)


### Bug Fixes

* **docker:** patch grpc-health-probe CVEs in image build ([#1236](https://github.com/diillson/chatcli/issues/1236)) ([958bf05](https://github.com/diillson/chatcli/commit/958bf05df938ef17fc3717af2970fbaaa163a8a9))

## [1.169.2](https://github.com/diillson/chatcli/compare/v1.169.1...v1.169.2) (2026-07-21)


### Bug Fixes

* session /max-tokens override reflects in agent, coder and config ([#1234](https://github.com/diillson/chatcli/issues/1234)) ([c7eb442](https://github.com/diillson/chatcli/commit/c7eb4428558fba516d049805e2d5127ebc19ee71))

## [1.169.1](https://github.com/diillson/chatcli/compare/v1.169.0...v1.169.1) (2026-07-21)


### Bug Fixes

* Bedrock compaction budget fallbacks and bracket-style tool call parsing ([#1232](https://github.com/diillson/chatcli/issues/1232)) ([21d6d56](https://github.com/diillson/chatcli/commit/21d6d56e1dbdf87b9ee21442bf36ace397f4c2ef))

## [1.169.0](https://github.com/diillson/chatcli/compare/v1.168.1...v1.169.0) (2026-07-21)


### Features

* **bedrock:** BEDROCK_MODEL selects the default model ([#1230](https://github.com/diillson/chatcli/issues/1230)) ([0563d9f](https://github.com/diillson/chatcli/commit/0563d9f161d163f8f9c10b1158079cab7f611cc8))

## [1.168.1](https://github.com/diillson/chatcli/compare/v1.168.0...v1.168.1) (2026-07-21)


### Bug Fixes

* **bedrock:** control plane uses the corporate HTTP client and bounded listing ([#1227](https://github.com/diillson/chatcli/issues/1227)) ([6eb8bce](https://github.com/diillson/chatcli/commit/6eb8bce2d64db292865ca12f6d93bd02171c3ea6))
* **bedrock:** invoke Opus 4.8/4.7 and Sonnet 4 through global inference profiles ([#1228](https://github.com/diillson/chatcli/issues/1228)) ([30f124d](https://github.com/diillson/chatcli/commit/30f124d6f8b1f113df784d962f120d115b76d365))

## [1.168.0](https://github.com/diillson/chatcli/compare/v1.167.0...v1.168.0) (2026-07-21)


### Features

* **bedrock:** custom endpoint overrides for corporate DNS and VPC ([#1225](https://github.com/diillson/chatcli/issues/1225)) ([e6555fc](https://github.com/diillson/chatcli/commit/e6555fc1074b5a99dce70fb27576b7a84a2ce217))

## [1.167.0](https://github.com/diillson/chatcli/compare/v1.166.1...v1.167.0) (2026-07-20)


### Features

* **session:** proactive cross-session recall with tolerant search and titles ([#1223](https://github.com/diillson/chatcli/issues/1223)) ([034c11e](https://github.com/diillson/chatcli/commit/034c11e741e0cc41024c7f46dbcd7a7e649d913f))

## [1.166.1](https://github.com/diillson/chatcli/compare/v1.166.0...v1.166.1) (2026-07-20)


### Bug Fixes

* **model:** preserve delegate prompt and show routed model in turn spinner ([#1220](https://github.com/diillson/chatcli/issues/1220)) ([70124d2](https://github.com/diillson/chatcli/commit/70124d228bef3b1636d38045d512564be2e123e1))

## [1.166.0](https://github.com/diillson/chatcli/compare/v1.165.1...v1.166.0) (2026-07-19)


### Features

* **park:** capture user messages typed while parked as resume directives ([#1210](https://github.com/diillson/chatcli/issues/1210)) ([ac14ea1](https://github.com/diillson/chatcli/commit/ac14ea1162c44122b433b4e5a77e4d5a6b793794))

## [1.165.1](https://github.com/diillson/chatcli/compare/v1.165.0...v1.165.1) (2026-07-19)


### Bug Fixes

* **agent:** close native tool_call batches on park and pair results positionally ([#1208](https://github.com/diillson/chatcli/issues/1208)) ([81eeea9](https://github.com/diillson/chatcli/commit/81eeea96a54793625f32e82ad5ebc37fb564b394))

## [1.165.0](https://github.com/diillson/chatcli/compare/v1.164.0...v1.165.0) (2026-07-17)


### Features

* **session:** MCP session autosave by default and bounded machine-session lifecycle ([#1206](https://github.com/diillson/chatcli/issues/1206)) ([7b81b48](https://github.com/diillson/chatcli/commit/7b81b48a720d390b27918758c21284a21afcacef))

## [1.164.0](https://github.com/diillson/chatcli/compare/v1.163.0...v1.164.0) (2026-07-17)


### Features

* **memory:** derive rollups from the episodic record ([#1205](https://github.com/diillson/chatcli/issues/1205)) ([c90cdd3](https://github.com/diillson/chatcli/commit/c90cdd3716ea82832f88d98953f7470fdfa948c4))
* **memory:** episodic timeline with temporal recall ([#1202](https://github.com/diillson/chatcli/issues/1202)) ([ba734b9](https://github.com/diillson/chatcli/commit/ba734b968ba8c4d5a40c6476e192723e87c75219))
* **memory:** proactive auto-recall in index mode ([#1204](https://github.com/diillson/chatcli/issues/1204)) ([0f46f9e](https://github.com/diillson/chatcli/commit/0f46f9e2c619951c94e824a11b4e7fce3a893c1b))
* **session:** sessions become retrievable memory ([#1203](https://github.com/diillson/chatcli/issues/1203)) ([bfe78d1](https://github.com/diillson/chatcli/commit/bfe78d1f7b1946a1db5c15b3ccb44e8b86bb342f))


### Bug Fixes

* **devin:** drop identity coercion and accept tool tag alias ([#1200](https://github.com/diillson/chatcli/issues/1200)) ([1dc0c8e](https://github.com/diillson/chatcli/commit/1dc0c8eb3f9738994c04d3507754623054b15153))

## [1.163.0](https://github.com/diillson/chatcli/compare/v1.162.1...v1.163.0) (2026-07-16)


### Features

* **mcp-server:** full ChatCLI experience parity over MCP ([#1198](https://github.com/diillson/chatcli/issues/1198)) ([b3b33d9](https://github.com/diillson/chatcli/commit/b3b33d95da8775950480a8f9e73fdf266648e746))

## [1.162.1](https://github.com/diillson/chatcli/compare/v1.162.0...v1.162.1) (2026-07-14)


### Bug Fixes

* **scheduler:** re-arm park polling in place to survive rescheduling ([#1196](https://github.com/diillson/chatcli/issues/1196)) ([76066f7](https://github.com/diillson/chatcli/commit/76066f71adef345427c966e18e614aa693ccec6d))

## [1.162.0](https://github.com/diillson/chatcli/compare/v1.161.0...v1.162.0) (2026-07-14)


### Features

* **agent:** [@model](https://github.com/model) tool — AI-driven model/provider routing with tiered catalog and delegate ([#1194](https://github.com/diillson/chatcli/issues/1194)) ([5de937d](https://github.com/diillson/chatcli/commit/5de937de26be49a86dae407171851c878454c269))

## [1.161.0](https://github.com/diillson/chatcli/compare/v1.160.2...v1.161.0) (2026-07-13)


### Features

* **mcp:** re-export connected MCP servers' tools on the mcp-server surface ([#1191](https://github.com/diillson/chatcli/issues/1191)) ([d45a006](https://github.com/diillson/chatcli/commit/d45a00665fda69e2ecee4e0743453be511ad344f))

## [1.160.2](https://github.com/diillson/chatcli/compare/v1.160.1...v1.160.2) (2026-07-12)


### Bug Fixes

* **windows:** remove writer that broke the completion dropdown; welcome commit hash ([#1179](https://github.com/diillson/chatcli/issues/1179)) ([7712a06](https://github.com/diillson/chatcli/commit/7712a0614b8406d52dff3145b8bc50adcb717ee1))

## [1.160.1](https://github.com/diillson/chatcli/compare/v1.160.0...v1.160.1) (2026-07-12)


### Bug Fixes

* **windows:** repair coder mode input, path validation, prompt rendering and version info ([#1177](https://github.com/diillson/chatcli/issues/1177)) ([74c8b6e](https://github.com/diillson/chatcli/commit/74c8b6e92dd24b4daea155f78fa8ef7f0fdda64d))

## [1.160.0](https://github.com/diillson/chatcli/compare/v1.159.0...v1.160.0) (2026-07-12)


### Features

* **ui:** add ui/kit presentation components and fix help header styling ([#1164](https://github.com/diillson/chatcli/issues/1164)) ([3d190ac](https://github.com/diillson/chatcli/commit/3d190ac170380fba3258f880da74986448df191f))
* **ui:** adopt the sóbrio borderless treatment across chat, agent and coder ([#1175](https://github.com/diillson/chatcli/issues/1175)) ([b6c08c0](https://github.com/diillson/chatcli/commit/b6c08c0c214037887049a15f37bf878768bd332d))
* **ui:** align command surfaces on kit padding, rules and notices ([#1166](https://github.com/diillson/chatcli/issues/1166)) ([59eb0a2](https://github.com/diillson/chatcli/commit/59eb0a2f77598e9ac2c646bfabe5263b7cf51b35))
* **ui:** make the welcome screen responsive and theme-aware ([#1168](https://github.com/diillson/chatcli/issues/1168)) ([0ac2d33](https://github.com/diillson/chatcli/commit/0ac2d3326177724e33f96006d168b8ac2696657f))
* **ui:** sweep agent timeline glyphs and rules onto the kit vocabulary ([#1167](https://github.com/diillson/chatcli/issues/1167)) ([9fcc24e](https://github.com/diillson/chatcli/commit/9fcc24e60dc396c57069e03e7937da2721ce5bfd))


### Bug Fixes

* **cli:** restore spinner, type-ahead queue and AltGr input in the Windows chat REPL ([#1163](https://github.com/diillson/chatcli/issues/1163)) ([c258cd2](https://github.com/diillson/chatcli/commit/c258cd2f435be4170bcc7a22c71b60a465843e52))
* **i18n:** honor CHATCLI_LANG from .env and detect the Windows locale ([#1176](https://github.com/diillson/chatcli/issues/1176)) ([829e4f4](https://github.com/diillson/chatcli/commit/829e4f45fc4081ebaecb85c31050da258ce3a04f))
* **i18n:** sentence-case display titles and notice-based session status ([#1173](https://github.com/diillson/chatcli/issues/1173)) ([754019f](https://github.com/diillson/chatcli/commit/754019f8820b0a846fea21c1cb29a4366a21d02b))
* **i18n:** strip variation selectors and embedded rules from the catalogs ([#1169](https://github.com/diillson/chatcli/issues/1169)) ([a371ba2](https://github.com/diillson/chatcli/commit/a371ba23f1fdb44e9255f06546ac2fb90bd089c5))
* **ui:** give warnings their own theme role ([#1174](https://github.com/diillson/chatcli/issues/1174)) ([43558e0](https://github.com/diillson/chatcli/commit/43558e0f923f18ff9c86262e7f5c4ea6540cc67a))

## [1.159.0](https://github.com/diillson/chatcli/compare/v1.158.0...v1.159.0) (2026-07-11)


### Features

* **mcp:** OAuth 2.1 authorization for remote MCP servers ([#1161](https://github.com/diillson/chatcli/issues/1161)) ([c41831f](https://github.com/diillson/chatcli/commit/c41831f1b22a4bd25366d335178529b06663a31e))

## [1.158.0](https://github.com/diillson/chatcli/compare/v1.157.0...v1.158.0) (2026-07-10)


### Features

* DEVIN provider — local Devin CLI as LLM transport ([#1157](https://github.com/diillson/chatcli/issues/1157)) ([695c4f1](https://github.com/diillson/chatcli/commit/695c4f196dd8b84b123221613829bb2bd84571d9))
* full MCP + ACP server surface — every tool, harness routing, skills as prompts ([#1160](https://github.com/diillson/chatcli/issues/1160)) ([c9d0801](https://github.com/diillson/chatcli/commit/c9d08018f789f663d5678c7f0499a35a9272c7c6))


### Bug Fixes

* **embedding:** circuit-break Bedrock credential failures instead of hammering AWS ([#1158](https://github.com/diillson/chatcli/issues/1158)) ([067554e](https://github.com/diillson/chatcli/commit/067554e9d83faf0317cfeb736288060cfa57229f))

## [1.157.0](https://github.com/diillson/chatcli/compare/v1.156.0...v1.157.0) (2026-07-10)


### Features

* GPT-5.6 family (Sol/Terra/Luna) + Codex client headers fix ([#1155](https://github.com/diillson/chatcli/issues/1155)) ([7f112ba](https://github.com/diillson/chatcli/commit/7f112ba7cfb03f97c240320fdec3ecfb0804499c))

## [1.156.0](https://github.com/diillson/chatcli/compare/v1.155.0...v1.156.0) (2026-07-10)


### Features

* **mcp:** dynamic tool discovery on tools/list_changed notifications ([#1153](https://github.com/diillson/chatcli/issues/1153)) ([dade143](https://github.com/diillson/chatcli/commit/dade14300d88c4fc1e2a772513236f02922c14d2))

## [1.155.0](https://github.com/diillson/chatcli/compare/v1.154.0...v1.155.0) (2026-07-09)


### Features

* **agent:** adaptive payload-cap recovery, bounded prompt floor and zero-loss compaction ([48f3c0c](https://github.com/diillson/chatcli/commit/48f3c0c54a401dc8d292d72883a6c7fe024921d9))


### Bug Fixes

* **plugins:** tolerate the CCR key syntax variants models actually produce ([8ebe661](https://github.com/diillson/chatcli/commit/8ebe661e923552ca2d63a06da526ff7cbb21b437))

## [1.154.0](https://github.com/diillson/chatcli/compare/v1.153.0...v1.154.0) (2026-07-08)


### Features

* add [@api-explorer](https://github.com/api-explorer) builtin for end-to-end API reconnaissance ([cc99eab](https://github.com/diillson/chatcli/commit/cc99eabc6ad72094fca0737d248c4a7fafed9ae5))

## [1.153.0](https://github.com/diillson/chatcli/compare/v1.152.0...v1.153.0) (2026-07-07)


### Features

* **skills:** match multi-word triggers in any word order ([#1146](https://github.com/diillson/chatcli/issues/1146)) ([3dae238](https://github.com/diillson/chatcli/commit/3dae238d77679c6db6973510e0c762f6fb97b7a2))
* **skills:** re-activate skills mid-loop in agent and coder modes ([#1144](https://github.com/diillson/chatcli/issues/1144)) ([b512e9c](https://github.com/diillson/chatcli/commit/b512e9c2fd85559c4ec32c7bab549578b4001c64))

## [1.152.0](https://github.com/diillson/chatcli/compare/v1.151.1...v1.152.0) (2026-07-05)


### Features

* **memory:** profile lifecycle, self-healing, chat persistence and deep user expertise layer ([#1133](https://github.com/diillson/chatcli/issues/1133)) ([ba7d594](https://github.com/diillson/chatcli/commit/ba7d5942cbe2ba71bdee737f6084347bd664ebbc))

## [1.151.1](https://github.com/diillson/chatcli/compare/v1.151.0...v1.151.1) (2026-07-04)


### Bug Fixes

* **plugins:** parse the flattened flag argv across builtin tools ([#1131](https://github.com/diillson/chatcli/issues/1131)) ([9aaf298](https://github.com/diillson/chatcli/commit/9aaf29815721b60409dcf79b74ad27d8a99d4a96))

## [1.151.0](https://github.com/diillson/chatcli/compare/v1.150.0...v1.151.0) (2026-07-03)


### Features

* **tools:** expose MCP tools through the [@tools](https://github.com/tools) catalog ([#1129](https://github.com/diillson/chatcli/issues/1129)) ([816245b](https://github.com/diillson/chatcli/commit/816245b6366a170d60ddcd9077ba98587305122a))

## [1.150.0](https://github.com/diillson/chatcli/compare/v1.149.2...v1.150.0) (2026-07-02)


### Features

* **agent:** defer the tool catalog — index plus on-demand [@tools](https://github.com/tools) describe ([#1125](https://github.com/diillson/chatcli/issues/1125)) ([e539687](https://github.com/diillson/chatcli/commit/e539687c1ec24ebe81fc6a326d4929b5dab6a116))
* **compress:** harden CCR reversibility and add runtime profiles ([#1119](https://github.com/diillson/chatcli/issues/1119)) ([ca39987](https://github.com/diillson/chatcli/commit/ca399877315237a1c13da7df7eb3a85443978cc2))
* **http:** structured HTTP client for the agent as the [@http](https://github.com/http) tool ([#1127](https://github.com/diillson/chatcli/issues/1127)) ([63f772d](https://github.com/diillson/chatcli/commit/63f772da746b1700d7f95a19b5f9a6e24795b8c5))
* **lsp:** expose semantic code navigation to the agent as the [@lsp](https://github.com/lsp) tool ([#1124](https://github.com/diillson/chatcli/issues/1124)) ([e6301f4](https://github.com/diillson/chatcli/commit/e6301f41253df0ff5d511abf10e6302553c775fa))
* **proc:** background-process supervision for the agent as the [@proc](https://github.com/proc) tool ([#1126](https://github.com/diillson/chatcli/issues/1126)) ([90e82ba](https://github.com/diillson/chatcli/commit/90e82ba230467d4843767ceeafc2c54649bd90f3))


### Bug Fixes

* **ctxmgr:** harden knowledge-mode durability, UTF-8 boundaries and retrieval cost ([#1122](https://github.com/diillson/chatcli/issues/1122)) ([78bbd62](https://github.com/diillson/chatcli/commit/78bbd62f9a4bff6297dcd35970da2e8d907f972f))
* **lint:** zero both module baselines and enforce full-module linting ([#1123](https://github.com/diillson/chatcli/issues/1123)) ([32b060c](https://github.com/diillson/chatcli/commit/32b060c233d921dd0e2115a7c7b2a972c42bd0a5))
* **memory:** eliminate silent memory-loss vectors and harden retrieval ([#1121](https://github.com/diillson/chatcli/issues/1121)) ([25ccfbc](https://github.com/diillson/chatcli/commit/25ccfbcd2614c9902e16c6f94e2b0ec74052f33d))

## [1.149.2](https://github.com/diillson/chatcli/compare/v1.149.1...v1.149.2) (2026-07-02)


### Bug Fixes

* **moa:** brief every MoA participant like a chat turn and grant read-only tools ([#1116](https://github.com/diillson/chatcli/issues/1116)) ([8acc383](https://github.com/diillson/chatcli/commit/8acc383e394d23feb940e81f4f65590fe16b3994))

## [1.149.1](https://github.com/diillson/chatcli/compare/v1.149.0...v1.149.1) (2026-07-02)


### Bug Fixes

* **bedrock:** route Fable 5 via Mantle and canonicalize profile IDs on the Messages wire ([#1114](https://github.com/diillson/chatcli/issues/1114)) ([726d110](https://github.com/diillson/chatcli/commit/726d1108c90c2c6f0db06b62679ca555d63c67d4))

## [1.149.0](https://github.com/diillson/chatcli/compare/v1.148.0...v1.149.0) (2026-07-01)


### Features

* **models:** Claude Sonnet 5 + GLM-5.2 + Bedrock Fable 5/Sonnet 5 support ([#1111](https://github.com/diillson/chatcli/issues/1111)) ([da7d91e](https://github.com/diillson/chatcli/commit/da7d91ef0cc8ecdc5ce2a853d5747bd3b5179ce1))

## [1.148.0](https://github.com/diillson/chatcli/compare/v1.147.0...v1.148.0) (2026-06-28)


### Features

* **graphview:** interactive grap-style, graph in agent, coder and chat ([#1107](https://github.com/diillson/chatcli/issues/1107)) ([b058dfc](https://github.com/diillson/chatcli/commit/b058dfca75f262e8e034263d4255e650424b157f))

## [1.147.0](https://github.com/diillson/chatcli/compare/v1.146.1...v1.147.0) (2026-06-26)


### Features

* live telemetry in agent/coder + on-demand CCR curation ([#1105](https://github.com/diillson/chatcli/issues/1105)) ([e5d501d](https://github.com/diillson/chatcli/commit/e5d501dd2ec5f7c6e4aa2ae2713597d61039c14a))

## [1.146.1](https://github.com/diillson/chatcli/compare/v1.146.0...v1.146.1) (2026-06-26)


### Bug Fixes

* **engine:** expand env vars and tilde in file tool paths ([#1103](https://github.com/diillson/chatcli/issues/1103)) ([6a38d3a](https://github.com/diillson/chatcli/commit/6a38d3a96bdddddfb03c777b5f036549bb0898d6))

## [1.146.0](https://github.com/diillson/chatcli/compare/v1.145.1...v1.146.0) (2026-06-25)


### Features

* self-evolution engine, in-core knowledge graph and memory quality ([#1101](https://github.com/diillson/chatcli/issues/1101)) ([436757c](https://github.com/diillson/chatcli/commit/436757cc7db4959bc92aeda7ea7f203ed1245483))

## [1.145.1](https://github.com/diillson/chatcli/compare/v1.145.0...v1.145.1) (2026-06-22)


### Bug Fixes

* **compress:** keep [@recall](https://github.com/recall) output full through compaction ([#1097](https://github.com/diillson/chatcli/issues/1097)) ([35417ce](https://github.com/diillson/chatcli/commit/35417ce7553a6d9f1e287154d1937781ad6f00b2))
* **scheduler:** synchronize JobStatus reads against concurrent transitions ([#1099](https://github.com/diillson/chatcli/issues/1099)) ([964b049](https://github.com/diillson/chatcli/commit/964b0493c6d7f6b13c21c8459cc3045b43d25e10))

## [1.145.0](https://github.com/diillson/chatcli/compare/v1.144.0...v1.145.0) (2026-06-22)


### Features

* native context compression, image compression and output-token reduction ([#1095](https://github.com/diillson/chatcli/issues/1095)) ([6df524d](https://github.com/diillson/chatcli/commit/6df524deb247535cfaf04b52e4384a9f798d0f07))

## [1.144.0](https://github.com/diillson/chatcli/compare/v1.143.1...v1.144.0) (2026-06-21)


### Features

* **plugins:** add [@diagram](https://github.com/diagram) builtin for embedded Graphviz rendering ([#1086](https://github.com/diillson/chatcli/issues/1086)) ([db27d2f](https://github.com/diillson/chatcli/commit/db27d2fac8267115ed416d5080ac670bafa08e58))
* **plugins:** add selectable system/embedded Graphviz backend to [@diagram](https://github.com/diagram) ([3ea68b5](https://github.com/diillson/chatcli/commit/3ea68b5f140db7b47e93ea5b9843e88f07ed3b53))

## [1.143.1](https://github.com/diillson/chatcli/compare/v1.143.0...v1.143.1) (2026-06-19)


### Bug Fixes

* **imagegen:** refresh model catalog and pin image HTTP calls to HTTP/1.1 ([#1084](https://github.com/diillson/chatcli/issues/1084)) ([4fc768e](https://github.com/diillson/chatcli/commit/4fc768e9864a23771fdf1b4d4e59bc1b8778a4d4))

## [1.143.0](https://github.com/diillson/chatcli/compare/v1.142.1...v1.143.0) (2026-06-18)


### Features

* multimodal vision input + multi-provider image editing ([#1082](https://github.com/diillson/chatcli/issues/1082)) ([cf0f397](https://github.com/diillson/chatcli/commit/cf0f3979fa33f1e8603621daeb71b22f1f75e569))

## [1.142.1](https://github.com/diillson/chatcli/compare/v1.142.0...v1.142.1) (2026-06-17)


### Bug Fixes

* **signals:** SIGINT during an operation must not cancel the session ([#1080](https://github.com/diillson/chatcli/issues/1080)) ([c6b81d3](https://github.com/diillson/chatcli/commit/c6b81d344e91407cae8f8e9644ce85262852d96b))

## [1.142.0](https://github.com/diillson/chatcli/compare/v1.141.1...v1.142.0) (2026-06-17)


### Features

* **docs-flatten:** ingest code and infra repos into knowledge bases ([#1078](https://github.com/diillson/chatcli/issues/1078)) ([08d81ce](https://github.com/diillson/chatcli/commit/08d81ceac1c8130e972add76a0e604a34fa76052))


### Bug Fixes

* **coder:** recover stdin after Ctrl+C at a security confirmation ([#1077](https://github.com/diillson/chatcli/issues/1077)) ([98ea5ae](https://github.com/diillson/chatcli/commit/98ea5ae1f56dc49aead79ab3ce0fde7360f264b6))

## [1.141.1](https://github.com/diillson/chatcli/compare/v1.141.0...v1.141.1) (2026-06-15)


### Bug Fixes

* **context:** re-chunk knowledge corpora on update and harden docs-flatten envelope ([#1061](https://github.com/diillson/chatcli/issues/1061)) ([e0c93d2](https://github.com/diillson/chatcli/commit/e0c93d2d044c26f1941432c3de51d66aee04d3e8))

## [1.141.0](https://github.com/diillson/chatcli/compare/v1.140.0...v1.141.0) (2026-06-15)


### Features

* full [@context](https://github.com/context) parity + [@registry-tags](https://github.com/registry-tags) sort/last ([#1059](https://github.com/diillson/chatcli/issues/1059)) ([ffc9be9](https://github.com/diillson/chatcli/commit/ffc9be9e9917592faec423349d8ca7381da0787a))

## [1.140.0](https://github.com/diillson/chatcli/compare/v1.139.0...v1.140.0) (2026-06-14)


### Features

* **context:** autonomous knowledge-base management via [@context](https://github.com/context) ([#1058](https://github.com/diillson/chatcli/issues/1058)) ([6fe30ec](https://github.com/diillson/chatcli/commit/6fe30ec866a51bfab228fb16eeb73d8e19c5ee3a))
* **plugins:** add [@registry-tags](https://github.com/registry-tags) and [@wikipedia](https://github.com/wikipedia) builtins ([#1054](https://github.com/diillson/chatcli/issues/1054)) ([1cba9ae](https://github.com/diillson/chatcli/commit/1cba9aefb4ce899da5660acb51cb5a939a40b210))

## [1.139.0](https://github.com/diillson/chatcli/compare/v1.138.0...v1.139.0) (2026-06-13)


### Features

* **transcription:** pure-Go OGG/Opus decoding and actionable ffmpeg guidance ([#1051](https://github.com/diillson/chatcli/issues/1051)) ([48d9def](https://github.com/diillson/chatcli/commit/48d9def5fe5f09f33416a86fb1565cdefbb4e4cd))

## [1.138.0](https://github.com/diillson/chatcli/compare/v1.137.0...v1.138.0) (2026-06-12)


### Features

* **plugins:** bring [@docs-flatten](https://github.com/docs-flatten) in as a builtin tool ([#1049](https://github.com/diillson/chatcli/issues/1049)) ([9ddecc3](https://github.com/diillson/chatcli/commit/9ddecc3d4b32497c558716f8bd231079c3e1b40e))

## [1.137.0](https://github.com/diillson/chatcli/compare/v1.136.2...v1.137.0) (2026-06-11)


### Features

* **tls:** global corporate TLS trust overrides for all outbound clients ([#1047](https://github.com/diillson/chatcli/issues/1047)) ([58fc594](https://github.com/diillson/chatcli/commit/58fc5940f082e16e1df80bc2028ad39ac67f44c7))

## [1.136.2](https://github.com/diillson/chatcli/compare/v1.136.1...v1.136.2) (2026-06-11)


### Bug Fixes

* **catalog:** stop StackSpot from falling back to the tiny 50K context default ([#1044](https://github.com/diillson/chatcli/issues/1044)) ([60fe8f5](https://github.com/diillson/chatcli/commit/60fe8f5fd0e760c0703366124d55890c906b8d83))
* **completer:** offer the knowledge mode after /context --mode ([#1046](https://github.com/diillson/chatcli/issues/1046)) ([e36e800](https://github.com/diillson/chatcli/commit/e36e800a1fd67f53b04c97ab965a7c6f86694c45))

## [1.136.1](https://github.com/diillson/chatcli/compare/v1.136.0...v1.136.1) (2026-06-11)


### Bug Fixes

* **context:** bound knowledge retrieval cost by query, not corpus size ([#1041](https://github.com/diillson/chatcli/issues/1041)) ([50fc08e](https://github.com/diillson/chatcli/commit/50fc08e3d6b9914d85c32c57af51358d9f716a4a))
* **ui:** clamp the spinner to one terminal row and give [@knowledge](https://github.com/knowledge) a short call label ([#1043](https://github.com/diillson/chatcli/issues/1043)) ([d57ea2c](https://github.com/diillson/chatcli/commit/d57ea2c094ac0a31a8af358e5eaa22757d635928))

## [1.136.0](https://github.com/diillson/chatcli/compare/v1.135.0...v1.136.0) (2026-06-10)


### Features

* **context:** [@knowledge](https://github.com/knowledge) tool — pull-side retrieval for agent/coder ([#1039](https://github.com/diillson/chatcli/issues/1039)) ([3e03ac8](https://github.com/diillson/chatcli/commit/3e03ac8c00722e90883dc449ca94c625a66a1261))
* **context:** knowledge mode — index-card attach + keyless hybrid retrieval ([#1037](https://github.com/diillson/chatcli/issues/1037)) ([9c01a06](https://github.com/diillson/chatcli/commit/9c01a0612160934724058985a064b7593a847923))


### Bug Fixes

* **i18n:** stop x/text from stamping MISSING into argless lookups ([#1040](https://github.com/diillson/chatcli/issues/1040)) ([05fdda2](https://github.com/diillson/chatcli/commit/05fdda24f59759333c17b19dddc176f31758122d))

## [1.135.0](https://github.com/diillson/chatcli/compare/v1.134.0...v1.135.0) (2026-06-10)


### Features

* **transcription:** embedded offline Whisper STT via sherpa-onnx ([#1035](https://github.com/diillson/chatcli/issues/1035)) ([08749df](https://github.com/diillson/chatcli/commit/08749df172be14e807dbd95184b443a0cfe52940))

## [1.134.0](https://github.com/diillson/chatcli/compare/v1.133.0...v1.134.0) (2026-06-09)


### Features

* **webfetch:** render JS pages via headless browser escalation ([#1031](https://github.com/diillson/chatcli/issues/1031)) ([25e4bdc](https://github.com/diillson/chatcli/commit/25e4bdc867c4e1aa7d914a36b7aeb4dedebf2891))
* **websearch:** keyless fallback providers + Claude Fable 5 in catalog ([#1032](https://github.com/diillson/chatcli/issues/1032)) ([aa51ca2](https://github.com/diillson/chatcli/commit/aa51ca2290bedb7ded2bd6d0b85775a6eb07b0ad))


### Bug Fixes

* **embedding:** rebuild embedding provider on /reload ([#1030](https://github.com/diillson/chatcli/issues/1030)) ([31821a2](https://github.com/diillson/chatcli/commit/31821a27b4796150111c5ab6831937bcb105c35b))
* **operator:** resolve all 82 open gosec findings ([#1033](https://github.com/diillson/chatcli/issues/1033)) ([80aa68d](https://github.com/diillson/chatcli/commit/80aa68db9554490fa18566bab01575c81b129515))

## [1.133.0](https://github.com/diillson/chatcli/compare/v1.132.3...v1.133.0) (2026-06-09)


### Features

* **context:** semantic passage retrieval for /context attach ([#1029](https://github.com/diillson/chatcli/issues/1029)) ([e7f2f30](https://github.com/diillson/chatcli/commit/e7f2f3008bb2b2bcb70a71e040e64d4512f9733b))
* **memory:** blend cosine, lexical and temporal signals in retrieval ranking ([#1027](https://github.com/diillson/chatcli/issues/1027)) ([ba4c4cb](https://github.com/diillson/chatcli/commit/ba4c4cb593ec2ec63d6e4c240ba2c169a1dd7741))

## [1.132.3](https://github.com/diillson/chatcli/compare/v1.132.2...v1.132.3) (2026-06-08)


### Bug Fixes

* **webfetch:** retry with curl User-Agent on gateway 401/407 ([#1025](https://github.com/diillson/chatcli/issues/1025)) ([065d05c](https://github.com/diillson/chatcli/commit/065d05ced96fd8ea447621eb8fb9193cf75f0e65))

## [1.132.2](https://github.com/diillson/chatcli/compare/v1.132.1...v1.132.2) (2026-06-08)


### Bug Fixes

* **webfetch:** authenticate through corporate proxies with special-char credentials ([#1023](https://github.com/diillson/chatcli/issues/1023)) ([a2666ed](https://github.com/diillson/chatcli/commit/a2666ed861a44912483a34f96468b9fd4c31f399))

## [1.132.1](https://github.com/diillson/chatcli/compare/v1.132.0...v1.132.1) (2026-06-08)


### Bug Fixes

* **webfetch:** use browser User-Agent to avoid bot blocks ([#1020](https://github.com/diillson/chatcli/issues/1020)) ([70b6f28](https://github.com/diillson/chatcli/commit/70b6f28135563a1551320e6992e8925fce1ac7e2))

## [1.132.0](https://github.com/diillson/chatcli/compare/v1.131.0...v1.132.0) (2026-06-06)


### Features

* **gateway:** voice replies, embedded TTS and memory resilience ([#1011](https://github.com/diillson/chatcli/issues/1011)) ([cc06611](https://github.com/diillson/chatcli/commit/cc066117c3941447600f69c345087364c932dc86))

## [1.131.0](https://github.com/diillson/chatcli/compare/v1.130.0...v1.131.0) (2026-06-06)


### Features

* **imagegen:** Z.AI + MiniMax image backends, model-aware auto, and /model-image ([#1009](https://github.com/diillson/chatcli/issues/1009)) ([f2ab283](https://github.com/diillson/chatcli/commit/f2ab283bb090699569c78795b9cede84879b5259))

## [1.130.0](https://github.com/diillson/chatcli/compare/v1.129.0...v1.130.0) (2026-06-04)


### Features

* proactive messaging, productivity skills pack, and multimodal agent tools ([#1007](https://github.com/diillson/chatcli/issues/1007)) ([f5a23d5](https://github.com/diillson/chatcli/commit/f5a23d5b8d084d027fd6c6e07ea5618d5c30012a))

## [1.129.0](https://github.com/diillson/chatcli/compare/v1.128.1...v1.129.0) (2026-06-03)


### Features

* **gateway:** voice messages (transcription) + conversational replies ([#1004](https://github.com/diillson/chatcli/issues/1004)) ([3690b78](https://github.com/diillson/chatcli/commit/3690b783c8fdb17a7fdef1b5a4a34b719d5696e6))

## [1.128.1](https://github.com/diillson/chatcli/compare/v1.128.0...v1.128.1) (2026-06-02)


### Performance Improvements

* **prompt:** stable-first cache ordering + pull-first memory mode ([#989](https://github.com/diillson/chatcli/issues/989)) ([50346ef](https://github.com/diillson/chatcli/commit/50346ef19685059a27ae067a5e900f2d216547ea))

## [1.128.0](https://github.com/diillson/chatcli/compare/v1.127.0...v1.128.0) (2026-06-01)


### Features

* add interactive ask_user tool for agent, coder and chat ([#987](https://github.com/diillson/chatcli/issues/987)) ([e07fb4d](https://github.com/diillson/chatcli/commit/e07fb4db7ad6e82e8bb19aecfe9b11c28cd003d2))

## [1.127.0](https://github.com/diillson/chatcli/compare/v1.126.0...v1.127.0) (2026-05-31)


### Features

* **cli:** interactive command palette overlay ([#985](https://github.com/diillson/chatcli/issues/985)) ([233274a](https://github.com/diillson/chatcli/commit/233274ad8fbf6e272a8c55b4457050fa45fabba0))

## [1.126.0](https://github.com/diillson/chatcli/compare/v1.125.0...v1.126.0) (2026-05-30)


### Features

* **cli:** gateway runtime model, /model + /max-tokens, 9 new themes ([#982](https://github.com/diillson/chatcli/issues/982)) ([0b1711b](https://github.com/diillson/chatcli/commit/0b1711b3c69bb75ffc9375eda48e9175e30f794a))


### Bug Fixes

* **gateway:** list stop in the /gateway usage hint ([#984](https://github.com/diillson/chatcli/issues/984)) ([16c55f9](https://github.com/diillson/chatcli/commit/16c55f9e14e70d658492dae83c7c0ccfa1d66505))

## [1.125.0](https://github.com/diillson/chatcli/compare/v1.124.0...v1.125.0) (2026-05-29)


### Features

* **ui:** unified color theme system + indentation-safe rendering ([#980](https://github.com/diillson/chatcli/issues/980)) ([10b11e9](https://github.com/diillson/chatcli/commit/10b11e96bd77b2d1ce57b8217e046d3ae1eb47e3))

## [1.124.0](https://github.com/diillson/chatcli/compare/v1.123.1...v1.124.0) (2026-05-29)


### Features

* **catalog:** add Claude Opus 4.8 with adaptive thinking and fast mode ([#978](https://github.com/diillson/chatcli/issues/978)) ([79e6f7f](https://github.com/diillson/chatcli/commit/79e6f7f59cadf4e90ef7eb5d471e28cf5076a151))

## [1.123.1](https://github.com/diillson/chatcli/compare/v1.123.0...v1.123.1) (2026-05-27)


### Bug Fixes

* **scheduler:** translate /jobs render output (i18n) ([#976](https://github.com/diillson/chatcli/issues/976)) ([07c38f5](https://github.com/diillson/chatcli/commit/07c38f5e34fa8f552421b39c24bfebc945aba4b2))

## [1.123.0](https://github.com/diillson/chatcli/compare/v1.122.5...v1.123.0) (2026-05-27)


### Features

* **gateway:** messaging gateway — Telegram, Slack, Discord, WhatsApp, Webhook ([#971](https://github.com/diillson/chatcli/issues/971)) ([7b4633a](https://github.com/diillson/chatcli/commit/7b4633a54a38c0181a9d48bfec1dcb74433cea91))
* **hub:** cross-channel conversation continuity via shared hub ([#975](https://github.com/diillson/chatcli/issues/975)) ([ee7c479](https://github.com/diillson/chatcli/commit/ee7c4791d79ba4bd64c7715aac740c8916e11a8f))
* **lsp:** language server diagnostics via /lsp ([#973](https://github.com/diillson/chatcli/issues/973)) ([77fb610](https://github.com/diillson/chatcli/commit/77fb610f478d030e77c9a179252ad6c3c569b2f5))
* memory hybrid capture, security & multi-provider robustness (Tiers A+B+partial C) ([#970](https://github.com/diillson/chatcli/issues/970)) ([fbee1b9](https://github.com/diillson/chatcli/commit/fbee1b942fa7e9eb205cae628fdf2c4d9e9f183c))
* **rpcserve:** MCP server + ACP agent over stdio ([#972](https://github.com/diillson/chatcli/issues/972)) ([3232ed0](https://github.com/diillson/chatcli/commit/3232ed0b49b302203a465119f0713d3f124d3c4d))

## [1.122.5](https://github.com/diillson/chatcli/compare/v1.122.4...v1.122.5) (2026-05-25)


### Bug Fixes

* **agent:** hard-break overlong words in result card wrap ([#968](https://github.com/diillson/chatcli/issues/968)) ([8750078](https://github.com/diillson/chatcli/commit/8750078fd63bf254da4490ae74ff4a80d94983ec))

## [1.122.4](https://github.com/diillson/chatcli/compare/v1.122.3...v1.122.4) (2026-05-25)


### Bug Fixes

* **agent:** wrap streamed tool output to box width ([#965](https://github.com/diillson/chatcli/issues/965)) ([b78e7de](https://github.com/diillson/chatcli/commit/b78e7de062d9daa65c5a267269fc010b3c46931b))

## [1.122.3](https://github.com/diillson/chatcli/compare/v1.122.2...v1.122.3) (2026-05-23)


### Bug Fixes

* **aiops:** dashboard PostMortem Close button missing and Ack does nothing ([#957](https://github.com/diillson/chatcli/issues/957)) ([7d7bcf2](https://github.com/diillson/chatcli/commit/7d7bcf24e8f62d4f683bf8ee75d51208fc67f50e))

## [1.122.2](https://github.com/diillson/chatcli/compare/v1.122.1...v1.122.2) (2026-05-23)


### Bug Fixes

* **aiops:** close GAP-07 — populate human-action status fields on Issue and PostMortem ([#955](https://github.com/diillson/chatcli/issues/955)) ([2a72471](https://github.com/diillson/chatcli/commit/2a724715e1276572cf136a7b3a184a3376b267c2))
* **helm:** swap broken bitnami/kubectl image to registry.k8s.io kubectl ([#954](https://github.com/diillson/chatcli/issues/954)) ([9ae4764](https://github.com/diillson/chatcli/commit/9ae47648858652547d02cfb7ebff8866f9af66b2))

## [1.122.1](https://github.com/diillson/chatcli/compare/v1.122.0...v1.122.1) (2026-05-23)


### Bug Fixes

* **aiops:** close GAP-06 — Helm CRD upgrade hook and parity tests ([#952](https://github.com/diillson/chatcli/issues/952)) ([bd30ad9](https://github.com/diillson/chatcli/commit/bd30ad9cfe9b166376def11760847d9fe112d11a))

## [1.122.0](https://github.com/diillson/chatcli/compare/v1.121.0...v1.122.0) (2026-05-23)


### Features

* **aiops:** close 5 gaps surfaced by 2026-05-23 chaos test ([#950](https://github.com/diillson/chatcli/issues/950)) ([68a4751](https://github.com/diillson/chatcli/commit/68a4751fba5172cbc246c6c301d623660334a969))

## [1.121.0](https://github.com/diillson/chatcli/compare/v1.120.0...v1.121.0) (2026-05-23)


### Features

* **auth:** TokenProvider with proactive OAuth refresh and retry-on-401 ([#948](https://github.com/diillson/chatcli/issues/948)) ([37af298](https://github.com/diillson/chatcli/commit/37af298ac71c1483785831536e9ee3ad52d27365))

## [1.120.0](https://github.com/diillson/chatcli/compare/v1.119.3...v1.120.0) (2026-05-21)


### Features

* **mcp:** complete channel push delivery, reactive triggers and persistence ([#946](https://github.com/diillson/chatcli/issues/946)) ([5a33b1e](https://github.com/diillson/chatcli/commit/5a33b1e6d6a95cdfc71418ca4c8c4c23ff685fea))

## [1.119.3](https://github.com/diillson/chatcli/compare/v1.119.2...v1.119.3) (2026-05-20)


### Bug Fixes

* **ui:** adaptive typewriter pacing so long replies do not crawl ([#944](https://github.com/diillson/chatcli/issues/944)) ([3e9d60e](https://github.com/diillson/chatcli/commit/3e9d60e6f2d7d86b82d926a276fc3aa63270123b))

## [1.119.2](https://github.com/diillson/chatcli/compare/v1.119.1...v1.119.2) (2026-05-20)


### Bug Fixes

* **ui:** unified bordered response envelope and responsive welcome ([#942](https://github.com/diillson/chatcli/issues/942)) ([d1a3d39](https://github.com/diillson/chatcli/commit/d1a3d39f8f14e2f0e25008dca6eabdc01a661ca3))

## [1.119.1](https://github.com/diillson/chatcli/compare/v1.119.0...v1.119.1) (2026-05-20)


### Bug Fixes

* **ui:** restore typewriter effect on assistant responses across chat/agent/coder ([#940](https://github.com/diillson/chatcli/issues/940)) ([f494ca9](https://github.com/diillson/chatcli/commit/f494ca996e32daf49361ab483b5835a6e4c340cc))

## [1.119.0](https://github.com/diillson/chatcli/compare/v1.118.1...v1.119.0) (2026-05-20)


### Features

* **ui:** cross-mode UI polish — i18n, red errors, lipgloss cards, unified banners ([#938](https://github.com/diillson/chatcli/issues/938)) ([2a47bdf](https://github.com/diillson/chatcli/commit/2a47bdf0f01b5a36e3444a219d7197616b8e8ac8))

## [1.118.1](https://github.com/diillson/chatcli/compare/v1.118.0...v1.118.1) (2026-05-19)


### Bug Fixes

* **coder:** distinct colors for user input and assistant text in compact UI ([#936](https://github.com/diillson/chatcli/issues/936)) ([671421f](https://github.com/diillson/chatcli/commit/671421fde8ba2e731bc667e0d47d4c3e55f37f0c))

## [1.118.0](https://github.com/diillson/chatcli/compare/v1.117.2...v1.118.0) (2026-05-17)


### Features

* Claude Code parity tool layer (atomic tools, [@todo](https://github.com/todo), multipatch, schema validation, per-tool policies) ([#922](https://github.com/diillson/chatcli/issues/922)) ([c82ed63](https://github.com/diillson/chatcli/commit/c82ed633fc4a361cc4a4a85b1f69393f08fd4a19))
* tool layer enterprise refactor (security UX + parallel orchestration + provider-agnostic tool_result) ([#920](https://github.com/diillson/chatcli/issues/920)) ([9da4abf](https://github.com/diillson/chatcli/commit/9da4abfb059c604cc08890b8cdb31fc2b8d51402))

## [1.117.2](https://github.com/diillson/chatcli/compare/v1.117.1...v1.117.2) (2026-05-15)


### Bug Fixes

* **mcp:** preserve trailing slash on Streamable HTTP endpoint URL ([#918](https://github.com/diillson/chatcli/issues/918)) ([6ba1a19](https://github.com/diillson/chatcli/commit/6ba1a19b21579c6b0205d02b4347d475483769b9))

## [1.117.1](https://github.com/diillson/chatcli/compare/v1.117.0...v1.117.1) (2026-05-15)


### Bug Fixes

* **mcp:** list text/event-stream first in Accept header ([#916](https://github.com/diillson/chatcli/issues/916)) ([8071ea5](https://github.com/diillson/chatcli/commit/8071ea54168802d9016344b25fccb59635be5641))

## [1.117.0](https://github.com/diillson/chatcli/compare/v1.116.0...v1.117.0) (2026-05-15)


### Features

* **mcp:** add Streamable HTTP transport (MCP 2025-03-26) ([#914](https://github.com/diillson/chatcli/issues/914)) ([7fde7a1](https://github.com/diillson/chatcli/commit/7fde7a1876de79b7161eee3a3d9f2adb7de7a2fe))

## [1.116.0](https://github.com/diillson/chatcli/compare/v1.115.0...v1.116.0) (2026-05-15)


### Features

* **moonshot:** add Moonshot (Kimi) provider with thinking-mode support ([#911](https://github.com/diillson/chatcli/issues/911)) ([bfbf1f1](https://github.com/diillson/chatcli/commit/bfbf1f1a20cb610ea0e575af5374422d45b2c84e))
* **qg:** 15-floor Quality Gate overhaul — fix Floor 3, add 6 floors, redesign table ([#912](https://github.com/diillson/chatcli/issues/912)) ([b698508](https://github.com/diillson/chatcli/commit/b698508e1507dfa418c47c3904c155e4f9baa551))

## [1.115.0](https://github.com/diillson/chatcli/compare/v1.114.0...v1.115.0) (2026-05-12)


### Features

* **mcp:** tier 1-3 server config extensions + autoApprove audit ([#909](https://github.com/diillson/chatcli/issues/909)) ([4086a6f](https://github.com/diillson/chatcli/commit/4086a6f4c6d0d3dfd41914fd3dcad35692803f07))

## [1.114.0](https://github.com/diillson/chatcli/compare/v1.113.1...v1.114.0) (2026-05-11)


### Features

* **skills:** session-scoped pin for multi-turn auto-injection ([#907](https://github.com/diillson/chatcli/issues/907)) ([512dde9](https://github.com/diillson/chatcli/commit/512dde99a75e4581a4373bc5fbff553ccc14b1bd))

## [1.113.1](https://github.com/diillson/chatcli/compare/v1.113.0...v1.113.1) (2026-05-08)


### Bug Fixes

* **coder:** restore terminal state after go-prompt so multiline (---) works ([#896](https://github.com/diillson/chatcli/issues/896)) ([316eb88](https://github.com/diillson/chatcli/commit/316eb88a7305b6276a30fc822d9c9be92b1c0963))

## [1.113.0](https://github.com/diillson/chatcli/compare/v1.112.2...v1.113.0) (2026-05-08)


### Features

* **mcp:** per-server commands + logs ring + manual reload ([#894](https://github.com/diillson/chatcli/issues/894)) ([258ad0d](https://github.com/diillson/chatcli/commit/258ad0db8d8a0474634f45eaf80093be2fe4b6de))


### Bug Fixes

* **coder:** use go-prompt for iteration input (paste + full width) ([#893](https://github.com/diillson/chatcli/issues/893)) ([86f4333](https://github.com/diillson/chatcli/commit/86f4333225a92d29d30d628aec2b290e814ede9d))
* **mcp:** inherit parent env, expand ${VAR}, and hot-reload from empty state ([#892](https://github.com/diillson/chatcli/issues/892)) ([2179c29](https://github.com/diillson/chatcli/commit/2179c29fad0522f158c736849dea7d1c02447b70))

## [1.112.2](https://github.com/diillson/chatcli/compare/v1.112.1...v1.112.2) (2026-05-08)


### Bug Fixes

* **mcp:** conserta lifecycle, framing stdio e integração com agent ([#889](https://github.com/diillson/chatcli/issues/889)) ([f625968](https://github.com/diillson/chatcli/commit/f62596807f0decda68d11d0f0dc24d3599e4813b))

## [1.112.1](https://github.com/diillson/chatcli/compare/v1.112.0...v1.112.1) (2026-05-05)


### Bug Fixes

* **park:** restore typing and termios after auto-resume ([#883](https://github.com/diillson/chatcli/issues/883)) ([b6942b4](https://github.com/diillson/chatcli/commit/b6942b4c5f493b535f807f6a3b1bf66fc213cea0))

## [1.112.0](https://github.com/diillson/chatcli/compare/v1.111.1...v1.112.0) (2026-05-05)


### Features

* **agent:** non-blocking park and auto-resume for the ReAct loop ([#879](https://github.com/diillson/chatcli/issues/879)) ([defa2e6](https://github.com/diillson/chatcli/commit/defa2e6312faae8ee3bee6b26c5b8fd6b733910f))


### Bug Fixes

* **operator:** tidy go.sum after fsnotify 1.10.1 bump ([#876](https://github.com/diillson/chatcli/issues/876)) ([ba6bdbf](https://github.com/diillson/chatcli/commit/ba6bdbfe2ed642abb7df49c8754adeafed571702))

## [1.111.1](https://github.com/diillson/chatcli/compare/v1.111.0...v1.111.1) (2026-04-30)


### Bug Fixes

* **bedrock:** list and dispatch every model the AWS account has access to ([#861](https://github.com/diillson/chatcli/issues/861)) ([7c1e0f7](https://github.com/diillson/chatcli/commit/7c1e0f78168aecbe85b6a408874924aef3fbd6f8))

## [1.111.0](https://github.com/diillson/chatcli/compare/v1.110.2...v1.111.0) (2026-04-28)


### Features

* **catalog,config:** real model windows + env defaults registry for /config ([#859](https://github.com/diillson/chatcli/issues/859)) ([dde952f](https://github.com/diillson/chatcli/commit/dde952fd119718583a245afdc04d8536e4e661e4))

## [1.110.2](https://github.com/diillson/chatcli/compare/v1.110.1...v1.110.2) (2026-04-28)


### Bug Fixes

* **llm:** final cache_control boundary + INFO request logs across providers ([#857](https://github.com/diillson/chatcli/issues/857)) ([e767a2a](https://github.com/diillson/chatcli/commit/e767a2ade4ab9ac5a1c155c006e2886df4c75a3d))

## [1.110.1](https://github.com/diillson/chatcli/compare/v1.110.0...v1.110.1) (2026-04-27)


### Bug Fixes

* **scheduler:** /schedule quote parser + recurring re-arm with cycle tracking ([#853](https://github.com/diillson/chatcli/issues/853)) ([a26cec4](https://github.com/diillson/chatcli/commit/a26cec4f88b4ad07766f8f3dd600ed1a57049bdb))
* **scheduler:** take per-job lock when snapshotting ([#855](https://github.com/diillson/chatcli/issues/855)) ([67d3d24](https://github.com/diillson/chatcli/commit/67d3d24fc3b243c0d3332253d82e98c6b17c294d))

## [1.110.0](https://github.com/diillson/chatcli/compare/v1.109.2...v1.110.0) (2026-04-27)


### Features

* **auth:** loopback OAuth callback for Anthropic w/ branded success redirect ([#841](https://github.com/diillson/chatcli/issues/841)) ([a91f768](https://github.com/diillson/chatcli/commit/a91f768259be797ba1ebb6bef60e9a846a0e9eca))


### Bug Fixes

* **claudeai:** coalesce cache_control markers to fit Anthropic 4-block cap ([#839](https://github.com/diillson/chatcli/issues/839)) ([8c02374](https://github.com/diillson/chatcli/commit/8c0237419b572082231070ea05c4835a879aa1c1))

## [1.109.2](https://github.com/diillson/chatcli/compare/v1.109.1...v1.109.2) (2026-04-26)


### Bug Fixes

* **rag-hyde:** correct openai dim, raise backfill cap, drop dead var ([#837](https://github.com/diillson/chatcli/issues/837)) ([27f4068](https://github.com/diillson/chatcli/commit/27f4068a51b866cba3ca78e826f6e84ee6c3bf70))

## [1.109.1](https://github.com/diillson/chatcli/compare/v1.109.0...v1.109.1) (2026-04-25)


### Bug Fixes

* **scheduler:** headless agent for /run, /agent, /coder + /jobs clear ([#835](https://github.com/diillson/chatcli/issues/835)) ([a5cf8fe](https://github.com/diillson/chatcli/commit/a5cf8fe29a37d1f678c22c22d00a5f4fb546a99d))

## [1.109.0](https://github.com/diillson/chatcli/compare/v1.108.0...v1.109.0) (2026-04-24)


### Features

* **scheduler:** durable chronos — /schedule, /wait, /jobs, daemon mode ([#832](https://github.com/diillson/chatcli/issues/832)) ([cb85ec7](https://github.com/diillson/chatcli/commit/cb85ec7a9e5af86534bee922bd11dd7bdab2ce89))
* **scheduler:** preflight shell commands against CoderMode policy ([#834](https://github.com/diillson/chatcli/issues/834)) ([00b0bd4](https://github.com/diillson/chatcli/commit/00b0bd449be6ac6ee0cb315a5224e48af5633dfd))

## [1.108.0](https://github.com/diillson/chatcli/compare/v1.107.0...v1.108.0) (2026-04-23)


### Miscellaneous Chores

* **release:** force release-please after unparseable commit body ([#830](https://github.com/diillson/chatcli/issues/830)) ([d8041d4](https://github.com/diillson/chatcli/commit/d8041d45097b3409bbdc0f02a7adc30d06a8eda3))

## [1.107.0](https://github.com/diillson/chatcli/compare/v1.106.1...v1.107.0) (2026-04-21)


### Features

* **agent,coder:** token efficiency pass — caching, early-exit, smart routing, slimmer prompts ([#827](https://github.com/diillson/chatcli/issues/827)) ([5e3ba2f](https://github.com/diillson/chatcli/commit/5e3ba2ff0dbc6fda8032f5a665b6f347f9ccdba5))

## [1.106.1](https://github.com/diillson/chatcli/compare/v1.106.0...v1.106.1) (2026-04-21)


### Bug Fixes

* **quality:** /plan dispatch, UX, Claude 4.6 compat, subcommands ([#825](https://github.com/diillson/chatcli/issues/825)) ([cdf79cc](https://github.com/diillson/chatcli/commit/cdf79cc93f68c2aa361b0d19e4878759f8c1ab7a))

## [1.106.0](https://github.com/diillson/chatcli/compare/v1.105.4...v1.106.0) (2026-04-20)


### Features

* **quality:** autocomplete + i18n for /thinking /refine /verify /plan /reflect ([#824](https://github.com/diillson/chatcli/issues/824)) ([4980c6b](https://github.com/diillson/chatcli/commit/4980c6b3b4f3bfd92d28f6eb8884e8ee936c62d0))
* **quality:** seven-pattern agent pipeline + k8s deps bump ([#822](https://github.com/diillson/chatcli/issues/822)) ([2541a3e](https://github.com/diillson/chatcli/commit/2541a3ec5461aec29b93c50be0bdd4df9e32eb32))

## [Unreleased]

### Features

* **agents:** seven-pattern quality pipeline — ReAct, Plan-and-Solve/ReWOO, Reflexion, RAG+HyDE, Self-Refine, Chain-of-Verification (CoVe), and a cross-provider reasoning backbone. New slashes `/plan`, `/refine`, `/verify`, `/reflect`, `/thinking`. New `/config quality` section. New embedding providers (Voyage, OpenAI) with pure-Go cosine vector store. See `docs/AGENT_PATTERNS.md` for the full integration map.
* **core:** enterprise tool calling, observability, and security hardening ([#768](https://github.com/diillson/chatcli/issues/768)) ([bbc6d76](https://github.com/diillson/chatcli/commit/bbc6d76e52e9aab225c17f5fb4c4b7bf4063c472))

## [1.105.4](https://github.com/diillson/chatcli/compare/v1.105.3...v1.105.4) (2026-04-19)


### Bug Fixes

* **operator:** unblock ScaleDeployment=0 with containment opt-in ([#810](https://github.com/diillson/chatcli/issues/810)) ([86d290d](https://github.com/diillson/chatcli/commit/86d290d3321951947cfb1e5aeca368c397006762))

## [1.105.3](https://github.com/diillson/chatcli/compare/v1.105.2...v1.105.3) (2026-04-19)


### Bug Fixes

* **operator:** CRB migration + chart-driven image tag + expanded remediation toolkit ([#808](https://github.com/diillson/chatcli/issues/808)) ([4ae8db4](https://github.com/diillson/chatcli/commit/4ae8db4903de7db0d020038f29be1f6863a5bf5f))

## [1.105.2](https://github.com/diillson/chatcli/compare/v1.105.1...v1.105.2) (2026-04-19)


### Bug Fixes

* **operator:** idempotent anomaly creation + broader diagnostic allowlist ([#806](https://github.com/diillson/chatcli/issues/806)) ([ea9dc9c](https://github.com/diillson/chatcli/commit/ea9dc9c5ccfee3491d52d1da232f1da7a7b039f0))

## [1.105.1](https://github.com/diillson/chatcli/compare/v1.105.0...v1.105.1) (2026-04-18)


### Bug Fixes

* **operator:** stop creating ClusterRoles at runtime (H5 hardening) ([#804](https://github.com/diillson/chatcli/issues/804)) ([a684407](https://github.com/diillson/chatcli/commit/a6844074e7bbaf94ba1942479f4a9ecb7fb2934f))

## [1.105.0](https://github.com/diillson/chatcli/compare/v1.104.0...v1.105.0) (2026-04-17)


### Features

* **cli:** hierarchical /config, SearxNG web search, full i18n sweep ([#802](https://github.com/diillson/chatcli/issues/802)) ([a310a90](https://github.com/diillson/chatcli/commit/a310a90416443eadc54da9b7ae0a9d7d9f2cdfbb))

## [1.104.0](https://github.com/diillson/chatcli/compare/v1.103.1...v1.104.0) (2026-04-16)


### Features

* **cli:** compact UX feedback + corporate-proxy payload recovery ([#800](https://github.com/diillson/chatcli/issues/800)) ([ad5a308](https://github.com/diillson/chatcli/commit/ad5a308dca6db4494780b0496cf0082f77339422))

## [1.103.1](https://github.com/diillson/chatcli/compare/v1.103.0...v1.103.1) (2026-04-16)


### Bug Fixes

* **bedrock:** stricter credential detection, IMDS control and SSO support ([#798](https://github.com/diillson/chatcli/issues/798)) ([8ea8c40](https://github.com/diillson/chatcli/commit/8ea8c40cfa395fd58e21d12bd891db83d0b47f03))

## [1.103.0](https://github.com/diillson/chatcli/compare/v1.102.0...v1.103.0) (2026-04-15)


### Features

* AWS Bedrock provider (Claude + GPT-OSS) with operator/helm support ([#796](https://github.com/diillson/chatcli/issues/796)) ([88145d5](https://github.com/diillson/chatcli/commit/88145d5156c37fcf9fca47b093cb1886513e445e))

## [1.102.0](https://github.com/diillson/chatcli/compare/v1.101.2...v1.102.0) (2026-04-15)


### Features

* **agent:** session sandbox, delegate subagent, webfetch filters ([#794](https://github.com/diillson/chatcli/issues/794)) ([84dc3a4](https://github.com/diillson/chatcli/commit/84dc3a4dfe19f8e7ff372a5c01a5cc68e747d2f6))

## [1.101.2](https://github.com/diillson/chatcli/compare/v1.101.1...v1.101.2) (2026-04-13)


### Bug Fixes

* **openai:** improve model listing for API keys and skip for OAuth ([#791](https://github.com/diillson/chatcli/issues/791)) ([a5c98a9](https://github.com/diillson/chatcli/commit/a5c98a9d7216e86d5226e3c0be732d50f046353e))

## [1.101.1](https://github.com/diillson/chatcli/compare/v1.101.0...v1.101.1) (2026-04-13)


### Bug Fixes

* sync operator go.mod/go.sum with root module dependencies ([#789](https://github.com/diillson/chatcli/issues/789)) ([2932351](https://github.com/diillson/chatcli/commit/29323511f6730a085618fa1eea8dcde7e1e76ef9))

## [1.101.0](https://github.com/diillson/chatcli/compare/v1.100.0...v1.101.0) (2026-04-13)


### Features

* **registry:** native skills.sh integration with multi-registry support ([#776](https://github.com/diillson/chatcli/issues/776)) ([5055a5d](https://github.com/diillson/chatcli/commit/5055a5d23af362767158a6b12d72dff11073f198))

## [1.100.0](https://github.com/diillson/chatcli/compare/v1.99.0...v1.100.0) (2026-04-11)


### Features

* **core:** per-turn model/effort routing for skills and agents ([#774](https://github.com/diillson/chatcli/issues/774)) ([c736c70](https://github.com/diillson/chatcli/commit/c736c70c34b031cb68bdb1b46eab216809814adb))

## [1.99.0](https://github.com/diillson/chatcli/compare/v1.98.0...v1.99.0) (2026-04-11)


### Features

* **core:** enterprise tool calling, observability, and security hardening ([#768](https://github.com/diillson/chatcli/issues/768)) ([bbc6d76](https://github.com/diillson/chatcli/commit/bbc6d76e52e9aab225c17f5fb4c4b7bf4063c472))
* **operator:** patch libcrypto3/libssl3 CVEs abased 1.98.0 ([#772](https://github.com/diillson/chatcli/issues/772)) ([97c0e92](https://github.com/diillson/chatcli/commit/97c0e92adc7f1afe426883e3c119829ae1513beb))

## [1.98.0](https://github.com/diillson/chatcli/compare/v1.97.4...v1.98.0) (2026-04-08)


### Features

* **provider:** add OpenRouter as LLM provider with full feature parity ([#765](https://github.com/diillson/chatcli/issues/765)) ([63e2237](https://github.com/diillson/chatcli/commit/63e223701b9bb68cf532804f2ca7350c3d26dc6e))

## [1.97.4](https://github.com/diillson/chatcli/compare/v1.97.3...v1.97.4) (2026-04-08)


### Bug Fixes

* **security:** upgrade Go stdlib to 1.26.2 to resolve 7 CVEs ([#763](https://github.com/diillson/chatcli/issues/763)) ([7fb650c](https://github.com/diillson/chatcli/commit/7fb650c12039632545276b6a65e690200b90f631))

## [1.97.3](https://github.com/diillson/chatcli/compare/v1.97.2...v1.97.3) (2026-04-07)


### Bug Fixes

* **docker:** patch CVE-2026-34986 in grpc-health-probe ([#761](https://github.com/diillson/chatcli/issues/761)) ([451540b](https://github.com/diillson/chatcli/commit/451540b007279128109444479f6ca5dc646436b5))

## [1.97.2](https://github.com/diillson/chatcli/compare/v1.97.1...v1.97.2) (2026-04-07)


### Bug Fixes

* **ci:** fix Cosign sign step — use tag resolution instead of broken inspect ([#759](https://github.com/diillson/chatcli/issues/759)) ([a90995e](https://github.com/diillson/chatcli/commit/a90995e816e545994f55807cd39753c73e2cee69))

## [1.97.1](https://github.com/diillson/chatcli/compare/v1.97.0...v1.97.1) (2026-04-07)


### Bug Fixes

* **docker:** harden images — distroless, Trivy gate, native multi-arch ([#757](https://github.com/diillson/chatcli/issues/757)) ([9f5313f](https://github.com/diillson/chatcli/commit/9f5313f678800c4f47be26a5f1fd72403b043517))

## [1.97.0](https://github.com/diillson/chatcli/compare/v1.96.1...v1.97.0) (2026-04-07)


### Features

* **operator:** hot-reload API keys from both Secret and ConfigMap ([#754](https://github.com/diillson/chatcli/issues/754)) ([4565146](https://github.com/diillson/chatcli/commit/4565146038559aa06c42db0f5f6de6c9210787cc))

## [1.96.1](https://github.com/diillson/chatcli/compare/v1.96.0...v1.96.1) (2026-04-06)


### Bug Fixes

* **operator:** sync golang.org/x/time to v0.15.0 matching main module ([#746](https://github.com/diillson/chatcli/issues/746)) ([629b26b](https://github.com/diillson/chatcli/commit/629b26b8748f175748a948d6ae304d7fa782113f))

## [1.96.0](https://github.com/diillson/chatcli/compare/v1.95.0...v1.96.0) (2026-04-06)


### Features

* **security:** enterprise security hardening — all 48 audit findings ([#733](https://github.com/diillson/chatcli/issues/733)) ([f0368e4](https://github.com/diillson/chatcli/commit/f0368e4c3f80dbad85f3470814c73f6fd0a8de68))

## [1.95.0](https://github.com/diillson/chatcli/compare/v1.94.1...v1.95.0) (2026-04-05)


### Features

* **mcp:** add built-in overrides with shadow + automatic fallback ([#731](https://github.com/diillson/chatcli/issues/731)) ([783eea7](https://github.com/diillson/chatcli/commit/783eea7932b3c6e95c247c5f3a06d1bb36d6b1a2))

## [1.94.1](https://github.com/diillson/chatcli/compare/v1.94.0...v1.94.1) (2026-04-05)


### Bug Fixes

* **helm:** skip multi-line block content when injecting changelog annotation ([#729](https://github.com/diillson/chatcli/issues/729)) ([535d683](https://github.com/diillson/chatcli/commit/535d683dc98c124ab5b1c4bdb209a970d5392a5d))

## [1.94.0](https://github.com/diillson/chatcli/compare/v1.93.3...v1.94.0) (2026-04-05)


### Features

* **helm:** add cosign signing, values schema, and chart documentation ([#727](https://github.com/diillson/chatcli/issues/727)) ([b7d3ee6](https://github.com/diillson/chatcli/commit/b7d3ee6fe6a3641f39efd17eec6bc1db1bad59d7))

## [1.93.3](https://github.com/diillson/chatcli/compare/v1.93.2...v1.93.3) (2026-04-05)


### Bug Fixes

* **helm:** add GHCR login step to publish workflow using ORAS ([#725](https://github.com/diillson/chatcli/issues/725)) ([ef19c8e](https://github.com/diillson/chatcli/commit/ef19c8e66140242a7a659289a4655b26f0e8a622))

## [1.93.2](https://github.com/diillson/chatcli/compare/v1.93.1...v1.93.2) (2026-04-05)


### Bug Fixes

* **helm:** add version consistency and set strict mode in chart packaging workflow ([#723](https://github.com/diillson/chatcli/issues/723)) ([f306f18](https://github.com/diillson/chatcli/commit/f306f182730f74c57cff6caff2c45381b8ae23c2))

## [1.93.1](https://github.com/diillson/chatcli/compare/v1.93.0...v1.93.1) (2026-04-05)


### Bug Fixes

* **helm:** update workflow to split ArtifactHub metadata per chart and enhance packaging process ([#721](https://github.com/diillson/chatcli/issues/721)) ([a024bb0](https://github.com/diillson/chatcli/commit/a024bb0b7ad5e934cf56ce4b9689c8ae5d230530))

## [1.93.0](https://github.com/diillson/chatcli/compare/v1.92.0...v1.93.0) (2026-04-05)


### Features

* **provider:** add ZAI and MiniMax LLM providers ([#719](https://github.com/diillson/chatcli/issues/719)) ([609339e](https://github.com/diillson/chatcli/commit/609339ea7671cafae7acc0ee1f65ca7bb2a7238e))

## [1.92.0](https://github.com/diillson/chatcli/compare/v1.91.0...v1.92.0) (2026-04-04)


### Features

* **ci:** auto-sync version to docs on release ([#718](https://github.com/diillson/chatcli/issues/718)) ([bee047b](https://github.com/diillson/chatcli/commit/bee047b34deb7eaaf27d3dc1de87799178ed0400))


### Bug Fixes

* **deps:** update dependencies and fix CVE-2026-33186 ([#716](https://github.com/diillson/chatcli/issues/716)) ([16f03d3](https://github.com/diillson/chatcli/commit/16f03d3974a334ccc28a63d150c8c81c1914b992))

## [1.91.0](https://github.com/diillson/chatcli/compare/v1.90.1...v1.91.0) (2026-04-03)


### Features

* **helm:** add ArtifactHub integration and enrich chart metadata ([#711](https://github.com/diillson/chatcli/issues/711)) ([dc89f68](https://github.com/diillson/chatcli/commit/dc89f68da3fd22dc4f64fc366925e37fee788782))


### Bug Fixes

* **helm:** split artifacthub-repo.yml into separate repository IDs ([#713](https://github.com/diillson/chatcli/issues/713)) ([5c7fd35](https://github.com/diillson/chatcli/commit/5c7fd353f70e30258ecc862f47fb41fed4b2bf69))

## [1.90.1](https://github.com/diillson/chatcli/compare/v1.90.0...v1.90.1) (2026-03-31)


### Bug Fixes

* **coder:** deduplicate tool calls, wait for user input, add multiline ([#708](https://github.com/diillson/chatcli/issues/708)) ([d9ac4c3](https://github.com/diillson/chatcli/commit/d9ac4c3cd9489ca945aa7097ad6bb4ed35099377))

## [1.90.0](https://github.com/diillson/chatcli/compare/v1.89.1...v1.90.0) (2026-03-31)


### Features

* **provider:** add GitHub Models marketplace provider ([#705](https://github.com/diillson/chatcli/issues/705)) ([cd96444](https://github.com/diillson/chatcli/commit/cd96444772dd4a70c1925cb67f1192fe1a6d28f4))

## [1.89.1](https://github.com/diillson/chatcli/compare/v1.89.0...v1.89.1) (2026-03-30)


### Bug Fixes

* **coder:** native function calling, compact UI, parser robustness ([#703](https://github.com/diillson/chatcli/issues/703)) ([41cbea1](https://github.com/diillson/chatcli/commit/41cbea137ac9b55d1dc4fa766f59248dee4522e2))

## [1.89.0](https://github.com/diillson/chatcli/compare/v1.88.3...v1.89.0) (2026-03-30)


### Features

* add MCP client mode, hooks system, web tools, cost tracking, worktrees, channels, and path-specific rules ([#701](https://github.com/diillson/chatcli/issues/701)) ([169779a](https://github.com/diillson/chatcli/commit/169779aabbdad57aa0e8773cebb14ed362d75636))

## [1.88.3](https://github.com/diillson/chatcli/compare/v1.88.2...v1.88.3) (2026-03-27)


### Bug Fixes

* **ux:** add mode awareness to system prompts and AI response language support ([#699](https://github.com/diillson/chatcli/issues/699)) ([e41c6f8](https://github.com/diillson/chatcli/commit/e41c6f8976ae041dc908013976f38bc1be662f5e))

## [1.88.2](https://github.com/diillson/chatcli/compare/v1.88.1...v1.88.2) (2026-03-26)


### Bug Fixes

* **history:** create parent directory for custom HISTORY_FILE path ([#697](https://github.com/diillson/chatcli/issues/697)) ([6603863](https://github.com/diillson/chatcli/commit/660386336673958e1ad4ca164941e61a8fff188b))

## [1.88.1](https://github.com/diillson/chatcli/compare/v1.88.0...v1.88.1) (2026-03-25)


### Bug Fixes

* **windows:** resolve shell via COMSPEC/SHELL env vars instead of hardcoded cmd.exe ([#695](https://github.com/diillson/chatcli/issues/695)) ([095e63e](https://github.com/diillson/chatcli/commit/095e63ebb0116e7dc52a0f784aa8d6a6fd93bcae))

## [1.88.0](https://github.com/diillson/chatcli/compare/v1.87.0...v1.88.0) (2026-03-25)


### Features

* **aiops:** add REST API authentication with hot-reload and dashboard login ([#693](https://github.com/diillson/chatcli/issues/693)) ([1740817](https://github.com/diillson/chatcli/commit/1740817fe137b71f4d475fa988dfbe90f4f4ad1b))

## [1.87.0](https://github.com/diillson/chatcli/compare/v1.86.0...v1.87.0) (2026-03-25)


### Features

* **aiops:** add node monitoring, ReAct loop, approval integration, agentic audit trail ([#691](https://github.com/diillson/chatcli/issues/691)) ([59d9d12](https://github.com/diillson/chatcli/commit/59d9d12512da7101ea5b97dcb36ad29378c06ee5))

## [1.86.0](https://github.com/diillson/chatcli/compare/v1.85.1...v1.86.0) (2026-03-24)


### Features

* **aiops:** add postmortem developer feedback, fix success rate, harden dashboard security ([#689](https://github.com/diillson/chatcli/issues/689)) ([7088c37](https://github.com/diillson/chatcli/commit/7088c37afa088690692e863ec1f8c8e6aff66b1e))

## [1.85.1](https://github.com/diillson/chatcli/compare/v1.85.0...v1.85.1) (2026-03-22)


### Bug Fixes

* **aiops:** fix double multiplication in success rate and calculate SLA compliance ([#687](https://github.com/diillson/chatcli/issues/687)) ([85427e0](https://github.com/diillson/chatcli/commit/85427e0078ffa7528b2331b2884d403803ac4da8))

## [1.85.0](https://github.com/diillson/chatcli/compare/v1.84.0...v1.85.0) (2026-03-22)


### Features

* **aiops:** wire all orphaned components — zero gaps between code and docs ([#685](https://github.com/diillson/chatcli/issues/685)) ([cfd6eda](https://github.com/diillson/chatcli/commit/cfd6edaa6f72ff7f4de8e494a5302a8ac39ab720))

## [1.84.0](https://github.com/diillson/chatcli/compare/v1.83.0...v1.84.0) (2026-03-22)


### Features

* **aiops:** multi-runbook support — different root causes generate different runbooks ([#683](https://github.com/diillson/chatcli/issues/683)) ([945c66a](https://github.com/diillson/chatcli/commit/945c66a09dcb44203969ae5c45caefe82f28ef90))

## [1.83.0](https://github.com/diillson/chatcli/compare/v1.82.0...v1.83.0) (2026-03-22)


### Features

* **aiops:** AI validates candidate runbook before execution ([#681](https://github.com/diillson/chatcli/issues/681)) ([dac1422](https://github.com/diillson/chatcli/commit/dac1422280844e57029a8dd48cbdfcd2eb9719c8))

## [1.82.0](https://github.com/diillson/chatcli/compare/v1.81.2...v1.82.0) (2026-03-22)


### Features

* **dashboard:** add Runbooks tab and configurable auto-refresh control ([#679](https://github.com/diillson/chatcli/issues/679)) ([aff8ef8](https://github.com/diillson/chatcli/commit/aff8ef84eb9d154716306a70191f5db9cc1f28ac))

## [1.81.2](https://github.com/diillson/chatcli/compare/v1.81.1...v1.81.2) (2026-03-22)


### Bug Fixes

* **operator:** add aiops field to Instance CRD schema in both Helm charts ([#677](https://github.com/diillson/chatcli/issues/677)) ([d8d796b](https://github.com/diillson/chatcli/commit/d8d796bb2f2de3456086b20d58977d5d781d06c0))

## [1.81.1](https://github.com/diillson/chatcli/compare/v1.81.0...v1.81.1) (2026-03-22)


### Bug Fixes

* **aiops:** remove extra argument in RecordIssueResolved call ([#675](https://github.com/diillson/chatcli/issues/675)) ([da05972](https://github.com/diillson/chatcli/commit/da05972a0716b27b177e38f4988adef42f2b255c))

## [1.81.0](https://github.com/diillson/chatcli/compare/v1.80.0...v1.81.0) (2026-03-22)


### Features

* **aiops:** configurable resilience, auto-resolve, and dedup invalidation ([#673](https://github.com/diillson/chatcli/issues/673)) ([4b6a000](https://github.com/diillson/chatcli/commit/4b6a0004229c084257de503bfb6eeb9221413d48))

## [1.80.0](https://github.com/diillson/chatcli/compare/v1.79.0...v1.80.0) (2026-03-22)


### Features

* add Google AI (Gemini) provider support and configuration options ([de71481](https://github.com/diillson/chatcli/commit/de7148104530deca8ec4fb26cb083d2b8f40cf51))
* add Google AI (Gemini) provider support and configuration options ([87dbec8](https://github.com/diillson/chatcli/commit/87dbec885058f3d24ad470e2e5e7782f388ea26b))
* add gRPC server mode, K8s watcher, and comprehensive documentation  ([#545](https://github.com/diillson/chatcli/issues/545)) ([76bc0b1](https://github.com/diillson/chatcli/commit/76bc0b11c564f0b8d98adc574a4b5f95f11a27ff))
* add support for OpenAI Responses API and enhance configuration options ([334f96e](https://github.com/diillson/chatcli/commit/334f96edf2bff4a013962c21863e5f12e5a68182))
* add task tracking system and Claude Sonnet 1M tokens beta support ([#461](https://github.com/diillson/chatcli/issues/461)) ([#462](https://github.com/diillson/chatcli/issues/462)) ([91203a1](https://github.com/diillson/chatcli/commit/91203a1d203f2256d2a0ed329c12f8161dc71137))
* **agent:** add 6 specialized built-in agents and fix worker LLM client resolution ([#582](https://github.com/diillson/chatcli/issues/582)) ([4171930](https://github.com/diillson/chatcli/commit/4171930ef51d6302b83bd501928cf71dd0f56ddf))
* **agent:** add Agents customizable feature and frontend-design skill with detailed UX principles and audit script, tokenizer to mode agent and coder ([#489](https://github.com/diillson/chatcli/issues/489)) ([#490](https://github.com/diillson/chatcli/issues/490)) ([71a2c9c](https://github.com/diillson/chatcli/commit/71a2c9c5f6e12f56a3bdb2336081a990ab333fa8))
* **agent:** add comprehensive command validation and execution framework ([#298](https://github.com/diillson/chatcli/issues/298)) ([#299](https://github.com/diillson/chatcli/issues/299)) ([7c83e03](https://github.com/diillson/chatcli/commit/7c83e03c7c4b72750d3e48013fcf458262283d81))
* **agent:** add multi-agent orchestration system with parallel workers ([#576](https://github.com/diillson/chatcli/issues/576)) ([68fcb62](https://github.com/diillson/chatcli/commit/68fcb62494d2b371f690928501c517766490c26a))
* **agent:** custom persona agents as dispatchable workers + orchestration improvements ([#578](https://github.com/diillson/chatcli/issues/578)) ([a2cc35a](https://github.com/diillson/chatcli/commit/a2cc35a4ab48d85bf09154fe3641074c4da2a58d))
* **agent:** implement enhanced UI and commands for Agent Mode ([#278](https://github.com/diillson/chatcli/issues/278)) ([#279](https://github.com/diillson/chatcli/issues/279)) ([8c742ae](https://github.com/diillson/chatcli/commit/8c742ae628163cc64a993040cc256ccfc19b2641))
* **aiops:** AI Insights & Remediations API, dashboard views, and Helm chart version sync ([#669](https://github.com/diillson/chatcli/issues/669)) ([54fde90](https://github.com/diillson/chatcli/commit/54fde90bd5c8698999550814a08315843e40d59b))
* **aiops:** expand remediation to all K8s workload types (54 actions) ([#661](https://github.com/diillson/chatcli/issues/661)) ([deee425](https://github.com/diillson/chatcli/commit/deee425f47cb60ff733f47c39c6912a9583580c9))
* **aiops:** manual resolve for escalated incidents via API and dashboard ([#667](https://github.com/diillson/chatcli/issues/667)) ([5a0946c](https://github.com/diillson/chatcli/commit/5a0946cf7e5952e67f0c258d8df29e8e2e93b18f))
* **auth:** implement OAuth2 login flow for OpenAI Codex/GPT Plus with ChatGPT backend support ([#508](https://github.com/diillson/chatcli/issues/508)) ([#509](https://github.com/diillson/chatcli/issues/509)) ([599aee5](https://github.com/diillson/chatcli/commit/599aee5285f29f674e193c2f3e57edbd6fad5edb))
* **cli,llm:** dynamic max_tokens handling and enhanced command guide ([#256](https://github.com/diillson/chatcli/issues/256)) ([2dfe5ae](https://github.com/diillson/chatcli/commit/2dfe5aeb5573c80d587031fbaa3e5d4896faa7d2))
* **cli,llm:** implement override for max_tokens across clients and CLI ([#267](https://github.com/diillson/chatcli/issues/267)) ([#268](https://github.com/diillson/chatcli/issues/268)) ([9236384](https://github.com/diillson/chatcli/commit/9236384cf975bdfd1f3c729312a5e243df90c7fd))
* **cli/docgen:** enhance documentation auto-generation and introduce `/coder` mode support ([#439](https://github.com/diillson/chatcli/issues/439)) ([#440](https://github.com/diillson/chatcli/issues/440)) ([b2961ec](https://github.com/diillson/chatcli/commit/b2961ec9d7abcf422b673d8d54ddea60e049d364))
* **cli:** add agent one-shot mode with auto-execution support ([#205](https://github.com/diillson/chatcli/issues/205)) ([#206](https://github.com/diillson/chatcli/issues/206)) ([9e90fbf](https://github.com/diillson/chatcli/commit/9e90fbfa0e916c05eed8df72a0467509605ed06b))
* **cli:** add deep inspection support for contexts and enhance CLI suggestions ([#322](https://github.com/diillson/chatcli/issues/322)) ([#323](https://github.com/diillson/chatcli/issues/323)) ([8c522c9](https://github.com/diillson/chatcli/commit/8c522c9949f155b30677dafc92fc3cf2754b1e22))
* **cli:** add one-shot execution for coder mode and improve translations ([#407](https://github.com/diillson/chatcli/issues/407)) ([f335db7](https://github.com/diillson/chatcli/commit/f335db764f7d3ed3181abd658e1730016cf75aa7))
* **cli:** add one-shot mode with prompt flags, provider, and model o… ([bc5b108](https://github.com/diillson/chatcli/commit/bc5b10819f873973302748134848a28b6a87fbb4))
* **cli:** add one-shot mode with prompt flags, provider, and model overrides ([8ff908e](https://github.com/diillson/chatcli/commit/8ff908e03557eaa09a414de406901285b6270cdb))
* **cli:** add sensitive data sanitization and enhance configuration … ([66ece6a](https://github.com/diillson/chatcli/commit/66ece6a54e1742116cc1e4456cdfefad021ea5c8))
* **cli:** add sensitive data sanitization and enhance configuration commands ([6b6e9c1](https://github.com/diillson/chatcli/commit/6b6e9c1dbbf031956b117748b10ee7b67c932c58))
* **cli:** add support for custom ignore patterns using .chatignore ([#316](https://github.com/diillson/chatcli/issues/316)) ([#317](https://github.com/diillson/chatcli/issues/317)) ([ff65d9e](https://github.com/diillson/chatcli/commit/ff65d9efbae92f75f740d25d524685f077a2907e))
* **cli:** add support for updating contexts and enhance context creation ([#325](https://github.com/diillson/chatcli/issues/325)) ([#326](https://github.com/diillson/chatcli/issues/326)) ([39e6100](https://github.com/diillson/chatcli/commit/39e610019a7bde471820a6b8e800abd088ff7028))
* **cli:** adiciona gerenciamento de sessões e geração de PR assistida por IA ([#246](https://github.com/diillson/chatcli/issues/246)) ([766e484](https://github.com/diillson/chatcli/commit/766e48421d3dce8ee9ba5e6b4a3c53f24a15440b))
* **cli:** Enhance AgentMode UX and refactor input handling ([9e527ce](https://github.com/diillson/chatcli/commit/9e527ceb37a6ed23884aa7f3bba87668360eb870))
* **cli:** enhance cancel operation, model switching, and user contex… ([b44d604](https://github.com/diillson/chatcli/commit/b44d604d0dfe77c09c1980a3a1616205b3c5c236))
* **cli:** enhance cancel operation, model switching, and user context handling ([745624e](https://github.com/diillson/chatcli/commit/745624e0fa461b6d63ef5e4eb779ebd2f7fac34f))
* **cli:** enhance coder mode with role-based context, stricter tool call validation, and execution profile management ([#411](https://github.com/diillson/chatcli/issues/411)) ([#412](https://github.com/diillson/chatcli/issues/412)) ([32de3b6](https://github.com/diillson/chatcli/commit/32de3b6e2b2134e8045d90e0024b43ecfe597ed4))
* **cli:** implement context management features and enhance dependencies ([#319](https://github.com/diillson/chatcli/issues/319)) ([#320](https://github.com/diillson/chatcli/issues/320)) ([f4705f3](https://github.com/diillson/chatcli/commit/f4705f318168eb87cc9b95c9c4bedb8c9c5fc413))
* **cli:** improve `/coder` mode behavior and enable batch tool execution ([#447](https://github.com/diillson/chatcli/issues/447)) ([#447](https://github.com/diillson/chatcli/issues/447)) ([#448](https://github.com/diillson/chatcli/issues/448)) ([0df3576](https://github.com/diillson/chatcli/commit/0df35761bd32f63a48e5ed4c30f73bd4715d1e77))
* **cli:** introduce coder mode and enhance agent UI ([#397](https://github.com/diillson/chatcli/issues/397)) ([#398](https://github.com/diillson/chatcli/issues/398)) ([19706c1](https://github.com/diillson/chatcli/commit/19706c1fdda11721f326e0bc749a1abfb0f90c0d))
* **cli:** remove outdated architecture and feature documentation ([#504](https://github.com/diillson/chatcli/issues/504)) ([#505](https://github.com/diillson/chatcli/issues/505)) ([8359aec](https://github.com/diillson/chatcli/commit/8359aecc52f03213a39c54aab409cee321995716))
* **cli:** replace `liner` with `go-prompt` for improved input handling ([#211](https://github.com/diillson/chatcli/issues/211)) ([#212](https://github.com/diillson/chatcli/issues/212)) ([b983584](https://github.com/diillson/chatcli/commit/b98358472c6c0a2a18741d457c470416621a6864))
* **coder:** add project-specific policy files and enhanced coder mode customizations ([#526](https://github.com/diillson/chatcli/issues/526)) ([#527](https://github.com/diillson/chatcli/issues/527)) ([558af57](https://github.com/diillson/chatcli/commit/558af570e9799eb31a6db0eb1929658981c606d8))
* **coder:** add robust security and governance system for `/coder` mode ([#453](https://github.com/diillson/chatcli/issues/453)) ([#454](https://github.com/diillson/chatcli/issues/454)) ([a948055](https://github.com/diillson/chatcli/commit/a948055d27422dab55294228b634fde8c32b0e42))
* **coder:** improve error handling, JSON compacting, and parsing logic in /coder mode ([#529](https://github.com/diillson/chatcli/issues/529)) ([#530](https://github.com/diillson/chatcli/issues/530)) ([bfb049b](https://github.com/diillson/chatcli/commit/bfb049b21bce7ae6c4caab9a8f26002cf41019a4))
* **coder:** production-ready [@coder](https://github.com/coder) and docs ([#520](https://github.com/diillson/chatcli/issues/520)) ([#521](https://github.com/diillson/chatcli/issues/521)) ([a5e7b69](https://github.com/diillson/chatcli/commit/a5e7b69e1db37ca462ac505e1791d4f9b4e2f1f6))
* **config:** implement documented env vars for bootstrap, memory, and worker config ([#609](https://github.com/diillson/chatcli/issues/609)) ([1791aa0](https://github.com/diillson/chatcli/commit/1791aa015c0c6c2cf717ea2c4fc1416fc541f90f))
* **core:** add memory system, conversation control, and context injection optimization ([#607](https://github.com/diillson/chatcli/issues/607)) ([c114fdc](https://github.com/diillson/chatcli/commit/c114fdc62eaf8b1572182d9fd476ca5c5b1590f2))
* **core:** add provider fallback chain, native tool use, MCP, message bus, and deployment wiring ([#604](https://github.com/diillson/chatcli/issues/604)) ([6776394](https://github.com/diillson/chatcli/commit/67763943886e7f6fdf6dad0e6cb28ee7f76156b8))
* **docs:** expand ChatCLI documentation with recipes, cookbook index, and advanced workflows ([#337](https://github.com/diillson/chatcli/issues/337)) ([#338](https://github.com/diillson/chatcli/issues/338)) ([97ff013](https://github.com/diillson/chatcli/commit/97ff013b9b4e27bc53453eb9e4ff5da0245b0bd5))
* Enhance CLI Control, Agent Mode, and Cancellable Operations ([a6799f5](https://github.com/diillson/chatcli/commit/a6799f5952e2912ed0eaae730f883b54b7bf034c))
* enhance model handling and token limits for ClaudeAI and OpenAI ([6cd1548](https://github.com/diillson/chatcli/commit/6cd1548b330b587a3055677c47893d062956211b))
* enhance model handling and token limits for ClaudeAI and OpenAI ([62b5cce](https://github.com/diillson/chatcli/commit/62b5ccea671f82e78961fa6727dea5489c715ad5))
* **grpc:** add keepalive, round-robin LB and headless Service for multi-replica support ([#559](https://github.com/diillson/chatcli/issues/559)) ([b829871](https://github.com/diillson/chatcli/commit/b829871c8dbb7b31561f9f3ab9bd004bf9f9907b))
* **i18n:** implement internationalization support and update error messages. ([#307](https://github.com/diillson/chatcli/issues/307)) ([#308](https://github.com/diillson/chatcli/issues/308)) ([386e213](https://github.com/diillson/chatcli/commit/386e2132d2c6777d6733d7e174d2f113b9351205))
* Implement Agentic AI Engine and Extensible Plugin System  ([#340](https://github.com/diillson/chatcli/issues/340)) ([#341](https://github.com/diillson/chatcli/issues/341)) ([cc6cbde](https://github.com/diillson/chatcli/commit/cc6cbde8584ddf2f15f671d28b24d97eef4e4029))
* inject K8s watcher context into agent/coder modes and add interactive /watch start/stop ([#547](https://github.com/diillson/chatcli/issues/547)) ([8d92615](https://github.com/diillson/chatcli/commit/8d926157d3b54aea8a2dbcaa4cf894cc65776543))
* introduce centralized catalog for model metadata and refactor LLM utilities ([811e00f](https://github.com/diillson/chatcli/commit/811e00ff201604ca08cb2f2b35c37e35713d4296))
* **llm:** add Ollama provider with support for local models ([#264](https://github.com/diillson/chatcli/issues/264)) ([#265](https://github.com/diillson/chatcli/issues/265)) ([df4a847](https://github.com/diillson/chatcli/commit/df4a8475da5b8d22bf3597f8df7999937e277386))
* **llm:** integrate xAI provider with support for Grok models ([#248](https://github.com/diillson/chatcli/issues/248)) ([#249](https://github.com/diillson/chatcli/issues/249)) ([28b2269](https://github.com/diillson/chatcli/commit/28b2269051ecdd8a4dc09c1adf18afeb3aa42ca8))
* **llm:** refactor realm handling and update StackSpot client configuration ([#304](https://github.com/diillson/chatcli/issues/304)) ([#305](https://github.com/diillson/chatcli/issues/305)) ([a1e490a](https://github.com/diillson/chatcli/commit/a1e490ab8e07102338f23062e5fb97f1bc9d70e5))
* **memory:** overhaul memory system with structured storage, smart retrieval and compaction ([#627](https://github.com/diillson/chatcli/issues/627)) ([8c0b11e](https://github.com/diillson/chatcli/commit/8c0b11e49f8a6bd9e8efde421b497047fa594169))
* multi-target K8s watcher with Prometheus scraping, Operator CRD, and Helm support ([#551](https://github.com/diillson/chatcli/issues/551)) ([60e2722](https://github.com/diillson/chatcli/commit/60e27228dbb66d073a38627ca1654c686fc80c3b))
* **multiline-remove:** rollback to v1.19.1 ([#217](https://github.com/diillson/chatcli/issues/217)) ([#218](https://github.com/diillson/chatcli/issues/218)) ([d1e4650](https://github.com/diillson/chatcli/commit/d1e465017506f55a50b0fc1341023a4204dc34ad))
* **operator:** add dedicated Helm chart for the AIOps operator ([#647](https://github.com/diillson/chatcli/issues/647)) ([9488263](https://github.com/diillson/chatcli/commit/9488263db9cf47f639928d574f1cc7d6602912d1))
* **operator:** add provider fallback chain support to Instance CRD ([#658](https://github.com/diillson/chatcli/issues/658)) ([d27942f](https://github.com/diillson/chatcli/commit/d27942f9500cab020839a500d7fc6c5c72e06c8d))
* **operator:** advanced AIOps remediation engine with deep diagnostics ([#641](https://github.com/diillson/chatcli/issues/641)) ([159d2bd](https://github.com/diillson/chatcli/commit/159d2bd270f3cc32d9f614c6533fb7b66097836e))
* **operator:** AIOps Platform v2 — enterprise-grade incident management ([#635](https://github.com/diillson/chatcli/issues/635)) ([93f73da](https://github.com/diillson/chatcli/commit/93f73da8ec12ac30bfadf2f8ccf775be39f19c3f))
* **operator:** AIOps platform with autonomous remediation ([#557](https://github.com/diillson/chatcli/issues/557)) ([ec9d4ab](https://github.com/diillson/chatcli/commit/ec9d4ab50d1b809c1fbb309b0a9ead36ee1e3172))
* **operator:** automatic rollback engine with structured snapshots ([#643](https://github.com/diillson/chatcli/issues/643)) ([541033f](https://github.com/diillson/chatcli/commit/541033fcf586ece156ce791964f393e4b1a70e90))
* parallel security policies, enhanced prompt UI, smart paste & keyboard navigation ([#585](https://github.com/diillson/chatcli/issues/585)) ([27bd66f](https://github.com/diillson/chatcli/commit/27bd66f7887212029c0646d51674fd44503fde03))
* **plugins-examples:** add `chatcli-eks` plugin for EKS cluster deployment ([#385](https://github.com/diillson/chatcli/issues/385)) ([#386](https://github.com/diillson/chatcli/issues/386)) ([5fec508](https://github.com/diillson/chatcli/commit/5fec5083d7b07a4be3dd9a7756f5b6106b78271a))
* **plugins-examples:** enhance `chatcli-coder` with `exec` command improvements ([#400](https://github.com/diillson/chatcli/issues/400)) ([#401](https://github.com/diillson/chatcli/issues/401)) ([2f5100a](https://github.com/diillson/chatcli/commit/2f5100a04cc8fc756721894883b3becf2b678822))
* **providers:** add dynamic model listing from provider APIs with autocomplete ([#633](https://github.com/diillson/chatcli/issues/633)) ([a0bad4f](https://github.com/diillson/chatcli/commit/a0bad4f40b11445febbd1aca9c8158c9284ebde0))
* refactor message building to avoid prompt duplication and add s… ([92a5c8b](https://github.com/diillson/chatcli/commit/92a5c8b284fe95bb4baa2841a001d57f0f8db5ac))
* refactor message building to avoid prompt duplication and add system-level instructions ([8f140b3](https://github.com/diillson/chatcli/commit/8f140b3035466595bbd6313459aa4627494908bc))
* refactor/audit remediation complete ([#622](https://github.com/diillson/chatcli/issues/622)) ([c506d54](https://github.com/diillson/chatcli/commit/c506d543ab64ff37f8e9bb45500823a9f223a4f5))
* remote resource discovery, builtin [@coder](https://github.com/coder) plugin, paste detection & Windows fixes ([#573](https://github.com/diillson/chatcli/issues/573)) ([cd979c7](https://github.com/diillson/chatcli/commit/cd979c7f9ca38c73b00fd904fe1dbd1fc6a7699b))
* **security:** enforce stricter file and directory permissions across CLI components ([#541](https://github.com/diillson/chatcli/issues/541)) ([4683b07](https://github.com/diillson/chatcli/commit/4683b0729ecb33b0af7e6252934ae516aa441ac9))
* **session:** add interactive local/remote session routing when connected to server ([#587](https://github.com/diillson/chatcli/issues/587)) ([#588](https://github.com/diillson/chatcli/issues/588)) ([7d797f9](https://github.com/diillson/chatcli/commit/7d797f9696a610a77a4047285b9e003b0a3d5659))
* update create document gihubpages. ([#328](https://github.com/diillson/chatcli/issues/328)) ([#329](https://github.com/diillson/chatcli/issues/329)) ([a1a5807](https://github.com/diillson/chatcli/commit/a1a5807e5a6ce09f79d4293b5f1d14509ad1354d))
* **welcome/UnitTests:** improve test robustness by adding error check for form parsing ([#200](https://github.com/diillson/chatcli/issues/200)) ([43ec5d5](https://github.com/diillson/chatcli/commit/43ec5d5ab007aed659640321500933590a4e47d5))


### Bug Fixes

* (test_stackspot_client): add and enhance unit tests, refactor for configurability ([#203](https://github.com/diillson/chatcli/issues/203)) ([6f10eee](https://github.com/diillson/chatcli/commit/6f10eeedef497ad441039c9f33983f134cf78a7d))
* add GHCR Docker image publishing and update image defaults ([#553](https://github.com/diillson/chatcli/issues/553)) ([f33f33e](https://github.com/diillson/chatcli/commit/f33f33eca981faaf3ab6666151434525519d0592))
* **agent:** enhance security and customization for Agent Mode ([#276](https://github.com/diillson/chatcli/issues/276)) ([e546cae](https://github.com/diillson/chatcli/commit/e546cae274e392c4981256d06d6b7fcd53c817c9))
* **agent:** Improve command parsing and resolve failing utility tests  ([#208](https://github.com/diillson/chatcli/issues/208)) ([#209](https://github.com/diillson/chatcli/issues/209)) ([ebc4a4c](https://github.com/diillson/chatcli/commit/ebc4a4cfe694b301643fe2e86d0a84b02ff88e21))
* **agent:** prevent screen clearing issue in certain terminal providers by refining redraw logic ([#287](https://github.com/diillson/chatcli/issues/287)) ([#288](https://github.com/diillson/chatcli/issues/288)) ([dc575e5](https://github.com/diillson/chatcli/commit/dc575e5a0cb64eccff9ee65af1c08429a32145ca))
* **agent:** replace SetReadDeadline with cross-platform stdin polling ([#600](https://github.com/diillson/chatcli/issues/600)) ([65aea94](https://github.com/diillson/chatcli/commit/65aea94c48d4886ad09fddca8e33a74a323ac2a8))
* **aiops:** PostMortem population, Review/Close state, Audit filters ([#663](https://github.com/diillson/chatcli/issues/663)) ([8c704f8](https://github.com/diillson/chatcli/commit/8c704f83c1a0fab3c03832958034b9e0b39360c1))
* **assets:** add demo GIF for chat CLI ([#313](https://github.com/diillson/chatcli/issues/313)) ([#314](https://github.com/diillson/chatcli/issues/314)) ([8463955](https://github.com/diillson/chatcli/commit/8463955a2c38733bd8ee2b29bd18c80418cc0eb4))
* **auth:** add automatic OAuth token refresh and retry on 401 errors ([#620](https://github.com/diillson/chatcli/issues/620)) ([43ebbe9](https://github.com/diillson/chatcli/commit/43ebbe9686ac1461878dfcf71a99dcb2403af79e))
* **auth:** resolve Anthropic OAuth token exchange failures ([#618](https://github.com/diillson/chatcli/issues/618)) ([412cd44](https://github.com/diillson/chatcli/commit/412cd44aa23037334fd41340410c8f4d0388f50c))
* **auth:** update Anthropic OAuth flow with PKCE and scope adjustments ([#543](https://github.com/diillson/chatcli/issues/543)) ([b3b3e8f](https://github.com/diillson/chatcli/commit/b3b3e8f1ef1a7f66f5f37634b67935e35b685067))
* **bootstrap,copilot:** use detectProjectDir for bootstrap and fix nil response panic ([#631](https://github.com/diillson/chatcli/issues/631)) ([caff01d](https://github.com/diillson/chatcli/commit/caff01da49d061768feca63f2909f8bc89308d40))
* **catalog:** add support for Claude Sonnet 4.5 with extended context window and aliases ([#295](https://github.com/diillson/chatcli/issues/295)) ([#296](https://github.com/diillson/chatcli/issues/296)) ([a78fda5](https://github.com/diillson/chatcli/commit/a78fda51d03e864687eec33f5e721eee9b2481e6))
* **chatcli-eks:** enhance Istio configuration and update plugin version ([#394](https://github.com/diillson/chatcli/issues/394)) ([#395](https://github.com/diillson/chatcli/issues/395)) ([54b4f23](https://github.com/diillson/chatcli/commit/54b4f231f49f8d8cbc6adbbcc35c82ba215dc68f))
* **chatcli-eks:** remove DynamoDB lock implementation and add Pulumi Cloud token support for non-interactive sessions ([#391](https://github.com/diillson/chatcli/issues/391)) ([#392](https://github.com/diillson/chatcli/issues/392)) ([cdc5c29](https://github.com/diillson/chatcli/commit/cdc5c29b00dc57822264c3971987063e5b234f84))
* **chat:** improve mode context sharing, response spacing and stdin handling ([#602](https://github.com/diillson/chatcli/issues/602)) ([99e5314](https://github.com/diillson/chatcli/commit/99e5314bf2058b322f90a5bd61aea336572f2490))
* **ci:** comment out pull_request triggers in CI workflow ([ef9b160](https://github.com/diillson/chatcli/commit/ef9b160fdf94dc33d00974ef93afbb421435e75e))
* **ci:** comment out pull_request triggers in CI workflow ([70e4020](https://github.com/diillson/chatcli/commit/70e402089dfced492174a596dcaa5d2975c043ee))
* **ci:** comment out pull_request triggers in CI workflow ([c078896](https://github.com/diillson/chatcli/commit/c078896ef121d1b422ec328cfc85b3e90fe20d75))
* **ci:** comment out pull_request triggers in CI workflow ([19d7fb5](https://github.com/diillson/chatcli/commit/19d7fb58c5eb62c9f8f55f1be7ef92231239dc0d))
* **ci:** comment out pull_request triggers in CI workflow ([5658413](https://github.com/diillson/chatcli/commit/5658413ff2e6ca7a5ce98b283db52d8d5a387ff1))
* **ci:** comment out pull_request triggers in CI workflow ([bc43e5c](https://github.com/diillson/chatcli/commit/bc43e5cd54058baa258baf01dbffd7c5c17707c7))
* **ci:** comment out pull_request triggers in CI workflow ([8bd1953](https://github.com/diillson/chatcli/commit/8bd19535059f83493bbdf19b73c05f730f564fb6))
* **cli,workflow:** add --raw flag, enforce tool-call syntax, and update release workflow togpt-5.2 ([#498](https://github.com/diillson/chatcli/issues/498)) ([000c61b](https://github.com/diillson/chatcli/commit/000c61b39acb32ff97456114745c9abb5763fc97))
* **cli/windows:** improve logger error handling and synchronous processing ([#537](https://github.com/diillson/chatcli/issues/537)) ([c65195d](https://github.com/diillson/chatcli/commit/c65195daefbb3e298ca86eb2070327e865b2a74d))
* **cli:** add build constraints for platform-specific signal files ([#231](https://github.com/diillson/chatcli/issues/231)) ([#232](https://github.com/diillson/chatcli/issues/232)) ([db6e1aa](https://github.com/diillson/chatcli/commit/db6e1aa707a7f518af8b700573858f250a3c6d82))
* **cli:** add command flag suggestions and improve ENV log configuration ([#261](https://github.com/diillson/chatcli/issues/261)) ([#262](https://github.com/diillson/chatcli/issues/262)) ([d85f46f](https://github.com/diillson/chatcli/commit/d85f46fbffb43a80ed49cd9a169b4c08ed29a1a0))
* **cli:** add HTML decoding and improved multiline command handling ([#424](https://github.com/diillson/chatcli/issues/424)) ([#425](https://github.com/diillson/chatcli/issues/425)) ([4951dbe](https://github.com/diillson/chatcli/commit/4951dbe4e75f29a3702324529affe1f4e7512d96))
* **cli:** add multiline tool args normalization and stricter validation in coder mode ([#414](https://github.com/diillson/chatcli/issues/414)) ([#415](https://github.com/diillson/chatcli/issues/415)) ([acc0717](https://github.com/diillson/chatcli/commit/acc0717f5a31e8a734b2a6cc5ff7fdb220b0f0b6))
* **cli:** add support for `--agent-id` flag and update docs/i18n for StackSpot integration ([#310](https://github.com/diillson/chatcli/issues/310)) ([#311](https://github.com/diillson/chatcli/issues/311)) ([d10c2a9](https://github.com/diillson/chatcli/commit/d10c2a9d9e885e42d72ad9f093f01033781f2514))
* **cli:** add support for customizable history file path and improve default paths ([#473](https://github.com/diillson/chatcli/issues/473)) ([#474](https://github.com/diillson/chatcli/issues/474)) ([1ac404d](https://github.com/diillson/chatcli/commit/1ac404dd386d3f7ac77ba5e2849d7efe9b027414))
* **cli:** clarify `--encoding base64` requirement in coder mode help text ([#421](https://github.com/diillson/chatcli/issues/421)) ([#422](https://github.com/diillson/chatcli/issues/422)) ([d45330c](https://github.com/diillson/chatcli/commit/d45330c7360c56d32f85162fef21ffc7a6c74c37))
* **cli:** correct escaping and trimming issues in argument parsing ([#467](https://github.com/diillson/chatcli/issues/467)) ([#468](https://github.com/diillson/chatcli/issues/468)) ([d23bf4d](https://github.com/diillson/chatcli/commit/d23bf4d1b6d3957e61d346d6ca720f2675a1a11e))
* **cli:** enforce reasoning step before tool execution in coder mode and improve error rendering ([#403](https://github.com/diillson/chatcli/issues/403)) ([#404](https://github.com/diillson/chatcli/issues/404)) ([7c90c6e](https://github.com/diillson/chatcli/commit/7c90c6e49aeabfee50d2f6fff333667293e1ba2a))
* **cli:** enforce single-line args in `/coder` mode tool calls ([#442](https://github.com/diillson/chatcli/issues/442)) ([#443](https://github.com/diillson/chatcli/issues/443)) ([3e5f3c7](https://github.com/diillson/chatcli/commit/3e5f3c7d3ad5128dfc5977e94ef20376c2fddc98))
* **cli:** enhance argument sanitization and add normalization improvements ([#476](https://github.com/diillson/chatcli/issues/476)) ([#477](https://github.com/diillson/chatcli/issues/477)) ([9bf1ec4](https://github.com/diillson/chatcli/commit/9bf1ec46eed62dfc137d23019e9ddd3f8d0b7d83))
* **cli:** enhance user input handling with multiline support and sign… ([#214](https://github.com/diillson/chatcli/issues/214)) ([#215](https://github.com/diillson/chatcli/issues/215)) ([eb78c68](https://github.com/diillson/chatcli/commit/eb78c68ea968dc8ec6e1b5276ac5e5901ac06743))
* **cli:** Ensure command history is saved on graceful exit ([#237](https://github.com/diillson/chatcli/issues/237)) ([#238](https://github.com/diillson/chatcli/issues/238)) ([5931166](https://github.com/diillson/chatcli/commit/5931166369c4f45990abf659c92585777c1b69b2))
* **cli:** ensure terminal state is reset after plugin installation confirmation ([#376](https://github.com/diillson/chatcli/issues/376)) ([#377](https://github.com/diillson/chatcli/issues/377)) ([097fdca](https://github.com/diillson/chatcli/commit/097fdca55770f1ff2cae6d0eb886423961fb6ff1))
* **cli:** improve context handling, parsing logic, and cancellation support ([#436](https://github.com/diillson/chatcli/issues/436)) ([#437](https://github.com/diillson/chatcli/issues/437)) ([a81a04f](https://github.com/diillson/chatcli/commit/a81a04f62cf68453b6c73865e7890c3b5230f2dc))
* **cli:** improve context subcommand autocompletions and flag handling ([#355](https://github.com/diillson/chatcli/issues/355)) ([#356](https://github.com/diillson/chatcli/issues/356)) ([14b7f36](https://github.com/diillson/chatcli/commit/14b7f36c65d60abfee5c8684dcd86196574df9c0))
* **cli:** improve executable validation and shell logic for cross-platform compatibility ([#470](https://github.com/diillson/chatcli/issues/470)) ([#471](https://github.com/diillson/chatcli/issues/471)) ([a00a581](https://github.com/diillson/chatcli/commit/a00a58104e6339622a9101d415e4152acfa2a08d))
* **cli:** improve handling of trailing backslashes in tool arguments ([#418](https://github.com/diillson/chatcli/issues/418)) ([488df78](https://github.com/diillson/chatcli/commit/488df78cee75b4f2167b8eb5110594bfd5aa6037))
* **cli:** improve line continuation normalization and sanitize tool arguments ([#464](https://github.com/diillson/chatcli/issues/464)) ([#465](https://github.com/diillson/chatcli/issues/465)) ([4cd89c3](https://github.com/diillson/chatcli/commit/4cd89c3499b749d22c1b66e57532c386287098d9))
* **cli:** improve plugin installation handling for GitHub/GitLab URLs ([#539](https://github.com/diillson/chatcli/issues/539)) ([ea5e4fa](https://github.com/diillson/chatcli/commit/ea5e4fa882b2caf63a8a417cc4f7f90bdce95a4a))
* **cli:** improve terminal handling, ANSI reset logic, and add robust unit tests ([#479](https://github.com/diillson/chatcli/issues/479)) ([#480](https://github.com/diillson/chatcli/issues/480)) ([f0b6a19](https://github.com/diillson/chatcli/commit/f0b6a1966ff6c6b5ff75fd9bc407dc6b7990a2c2))
* **cli:** memory worker saving, rewind input, memory autocomplete, NOTHING_NEW filtering ([#611](https://github.com/diillson/chatcli/issues/611)) ([4b3ee3e](https://github.com/diillson/chatcli/commit/4b3ee3ef509fc44243686c29646db8cf9097fa25))
* **cli:** refactor agent mode to streamline logic and improve markdown handling ([#433](https://github.com/diillson/chatcli/issues/433)) ([#434](https://github.com/diillson/chatcli/issues/434)) ([ab439d6](https://github.com/diillson/chatcli/commit/ab439d6b3dff6198af84c09088c5ed2f67b82c36))
* **cli:** refactor plugin execution with streaming support and enhance error handling ([#485](https://github.com/diillson/chatcli/issues/485)) ([#487](https://github.com/diillson/chatcli/issues/487)) ([fd8ae1f](https://github.com/diillson/chatcli/commit/fd8ae1f50e989bcff72d78da5dcbff01e1a4d538))
* **cli:** refine coder mode prompts and plugin filtering rules ([#427](https://github.com/diillson/chatcli/issues/427)) ([#428](https://github.com/diillson/chatcli/issues/428)) ([cdd0b74](https://github.com/diillson/chatcli/commit/cdd0b744cc9eeba2a7ead55ab65daa4db631e8c5))
* **cli:** replace `bufio.Scanner` with buffered reader for improved stream handling ([#535](https://github.com/diillson/chatcli/issues/535)) ([a675e85](https://github.com/diillson/chatcli/commit/a675e8569f265df0c016ef7b4fcb2631207e04b4))
* **cli:** replace shlex with custom multiline parser for tool args handling ([#430](https://github.com/diillson/chatcli/issues/430)) ([#431](https://github.com/diillson/chatcli/issues/431)) ([144501e](https://github.com/diillson/chatcli/commit/144501eed2a2a7baa9a0a7d5f52fd933c959d3de))
* **cli:** simplify dynamic header and footer formatting in AgentMode ([#234](https://github.com/diillson/chatcli/issues/234)) ([#235](https://github.com/diillson/chatcli/issues/235)) ([e5dea76](https://github.com/diillson/chatcli/commit/e5dea76d5ccbb35ef14b1e731beecd2ef0b397d9))
* **cli:** split `forceRefreshPrompt` by platform to improve compatibility ([#228](https://github.com/diillson/chatcli/issues/228)) ([#229](https://github.com/diillson/chatcli/issues/229)) ([74dd80f](https://github.com/diillson/chatcli/commit/74dd80f43e145bdece3b96487182a4a978df6529))
* **cli:** toolcall parser and terminal visuals ([#482](https://github.com/diillson/chatcli/issues/482)) ([#483](https://github.com/diillson/chatcli/issues/483)) ([4d67504](https://github.com/diillson/chatcli/commit/4d675047448e340497cedc67fef2012f652d609f))
* **coder:** clean JSON examples ([#523](https://github.com/diillson/chatcli/issues/523)) ([#524](https://github.com/diillson/chatcli/issues/524)) ([c78bd23](https://github.com/diillson/chatcli/commit/c78bd23e240804944e9e2dcca59946b0edf34782))
* **coderDoc:** update title and description for governance clarification ([#457](https://github.com/diillson/chatcli/issues/457)) ([#458](https://github.com/diillson/chatcli/issues/458)) ([00e1e56](https://github.com/diillson/chatcli/commit/00e1e5612f3eda02dcaf3bd6ff5513a56181f52a))
* **coder:** fix truncated command in security check and raw XML tags in response card ([#590](https://github.com/diillson/chatcli/issues/590)) ([#591](https://github.com/diillson/chatcli/issues/591)) ([6e0e692](https://github.com/diillson/chatcli/commit/6e0e6920a780e5d3f61747d189e7af275550b0b3))
* **coder:** improve error handling, JSON compacting, and parsing logic in /coder mode ([#532](https://github.com/diillson/chatcli/issues/532)) ([#533](https://github.com/diillson/chatcli/issues/533)) ([e08451f](https://github.com/diillson/chatcli/commit/e08451f23f6d74c85a85fa8677f937763e6ea1cb))
* **config:** remove init-based global config initialization ([#301](https://github.com/diillson/chatcli/issues/301)) ([#302](https://github.com/diillson/chatcli/issues/302)) ([d547ba6](https://github.com/diillson/chatcli/commit/d547ba64792b6c7b1e95cb111ca8889b922bf588))
* corrigindo erro no lint, nova linha redundante. ([d314362](https://github.com/diillson/chatcli/commit/d314362c9e63b358320d20d6e1416786c5d12870))
* **dependencies:** remove unused modules and migrate `syscall` to `x/sys/unix` in `cli/cli.go` ([#225](https://github.com/diillson/chatcli/issues/225)) ([#226](https://github.com/diillson/chatcli/issues/226)) ([de9f6c5](https://github.com/diillson/chatcli/commit/de9f6c5b6832c0331ad65f0c9703bd921b97576a))
* **docs-plugins:** improve formatting and provide code block examples in `agentic-plugins.md` ([#361](https://github.com/diillson/chatcli/issues/361)) ([#362](https://github.com/diillson/chatcli/issues/362)) ([a3f599f](https://github.com/diillson/chatcli/commit/a3f599fca10e66e908d8ec87ce80dad5da4bc7cc))
* docs(auth): update documentation for OAuth authentication support ([#511](https://github.com/diillson/chatcli/issues/511)) ([#512](https://github.com/diillson/chatcli/issues/512)) ([7a2e3d6](https://github.com/diillson/chatcli/commit/7a2e3d6090f3641c420d3c54aa76acc21a1fd476))
* docs(chatcli-eks): add Pulumi CLI installation instructions to README ([#388](https://github.com/diillson/chatcli/issues/388)) ([#389](https://github.com/diillson/chatcli/issues/389)) ([e960e5b](https://github.com/diillson/chatcli/commit/e960e5b531401db4336068a0353f534d9c79982b))
* **env:** temporarily disable environment variable check and update workflow secrets ([#284](https://github.com/diillson/chatcli/issues/284)) ([#285](https://github.com/diillson/chatcli/issues/285)) ([7303557](https://github.com/diillson/chatcli/commit/730355760baaf21312f31bbb8845f2f49163abe3))
* **fileCommand:** add progress tracking and file count during directo… ([0f7581e](https://github.com/diillson/chatcli/commit/0f7581e6c21869864caedf9aa883601c4fa4e703))
* **fileCommand:** add progress tracking and file count during directory scanning ([d04ebc2](https://github.com/diillson/chatcli/commit/d04ebc2a3dd8eed47de458d1aa660503e28f76ec))
* **gemini:** handle error when closing response body ([f2d2701](https://github.com/diillson/chatcli/commit/f2d2701b65239cbd8edd8686eecd802f4ae59d6a))
* **gemini:** handle error when closing response body ([14d6622](https://github.com/diillson/chatcli/commit/14d6622fc7c9ff1c43c0e4472930b210e6f7e9ff))
* **gemini:** simplify max tokens assignment logic ([7ae5b9a](https://github.com/diillson/chatcli/commit/7ae5b9a8dc03679cc480a6077f145c0a77e28df8))
* **gemini:** simplify max tokens assignment logic ([954df53](https://github.com/diillson/chatcli/commit/954df532b847f26f1c0dfe7cb43013c1e3dd2f71))
* **history:** add scoped history management with cross-mode context a… ([#593](https://github.com/diillson/chatcli/issues/593)) ([#594](https://github.com/diillson/chatcli/issues/594)) ([4d3b435](https://github.com/diillson/chatcli/commit/4d3b435d6c1da49d4a1d935bc98376e072ca3788))
* **http:** add HTTP/2 support to uTLS Chrome transport ([#596](https://github.com/diillson/chatcli/issues/596)) ([ef13739](https://github.com/diillson/chatcli/commit/ef1373975c6d70d1151096f3cded2a2b88384a39))
* **license:** add license headers to all source files ([#192](https://github.com/diillson/chatcli/issues/192)) ([#193](https://github.com/diillson/chatcli/issues/193)) ([2d8242b](https://github.com/diillson/chatcli/commit/2d8242ba58c263ebcb98cef84b6f801428190a09))
* **llm:** comment out cache control for text response in ClaudeAI client ([#517](https://github.com/diillson/chatcli/issues/517)) ([#518](https://github.com/diillson/chatcli/issues/518)) ([d2e4c97](https://github.com/diillson/chatcli/commit/d2e4c97c7856bf943917b5efda6c9432dcffee49))
* **llm:** introduce retry logic and customizable backoff for API clients ([#270](https://github.com/diillson/chatcli/issues/270)) ([#271](https://github.com/diillson/chatcli/issues/271)) ([0c1fd67](https://github.com/diillson/chatcli/commit/0c1fd671bb5fc45a08c5c8d592231037713d2b1b))
* **llm:** update OAuth support for ClaudeAI client with streaming response handling ([#514](https://github.com/diillson/chatcli/issues/514)) ([#515](https://github.com/diillson/chatcli/issues/515)) ([0f66e4a](https://github.com/diillson/chatcli/commit/0f66e4a2c987d7a2493bce21a07f7878fb384c22))
* **main:** update version comment for testing flow ([a679972](https://github.com/diillson/chatcli/commit/a679972efe02bd1459f627ce33f41f180e2599ca))
* **main:** update version comment for testing flow ([55b8fe9](https://github.com/diillson/chatcli/commit/55b8fe92ecec1ad4fb70670f9750cdede752cefa))
* **main:** update version comment for testing flow ([3436a77](https://github.com/diillson/chatcli/commit/3436a777bc3649b5cfd6c5be8226b30c1f153ed1))
* **main:** update version comment for testing flow ([e92c39c](https://github.com/diillson/chatcli/commit/e92c39cdbc5ccc978baa17804357edf9f66a803f))
* melhorando o gestor de versão. ([15379aa](https://github.com/diillson/chatcli/commit/15379aa9cde99f52396c76173b73607277978263))
* **memory:** check all profile fields before showing empty message ([#629](https://github.com/diillson/chatcli/issues/629)) ([9a2b769](https://github.com/diillson/chatcli/commit/9a2b769a2fcb58cec9c797b0dcaf2a1b31ec7e6e))
* **modeOneShot:** centralize one-shot handling in `HandleOneShotOrFatal` ([39466e0](https://github.com/diillson/chatcli/commit/39466e0bf16ec5bfb7f9ca2249090a4e35c5f0f0))
* **modeOneShot:** centralize one-shot handling in `HandleOneShotOrFatal` ([17cde1e](https://github.com/diillson/chatcli/commit/17cde1e3fc8b3ac12910b009f6eff28a1abdb224))
* **modeOneShot:** correct stdin example syntax in help message ([993b2ae](https://github.com/diillson/chatcli/commit/993b2ae39fc0a180ec6c9c7bcf5f2923ec27593c))
* **modeOneshot:** extend one-shot mode to support stdin input ([999ccdd](https://github.com/diillson/chatcli/commit/999ccdd3d2e36543efb931e81cfca30712e956fb))
* **modeOneshot:** extend one-shot mode to support stdin input ([22acb64](https://github.com/diillson/chatcli/commit/22acb642b5d5f9b4e8c89696ffdc3bb341154cfd))
* **modeOneShot:** normalize -p/--prompt flags without values in one-s… ([7ae143b](https://github.com/diillson/chatcli/commit/7ae143b767ca59c217477f69545054d84be57f7b))
* **modeOneShot:** normalize -p/--prompt flags without values in one-shot mode ([10e24da](https://github.com/diillson/chatcli/commit/10e24dafd8a3074f73a07549b1128af1e2e1f745))
* **modeOneShot:** streamline input validation and error messaging ([a789298](https://github.com/diillson/chatcli/commit/a789298a36360f7d2bb711613bf4f4f5d07e1136))
* nova mensagem de prompt para Assistante API OPENAI. ([19232d6](https://github.com/diillson/chatcli/commit/19232d6e9bc4da33ce86358911057bb71dfb39c7))
* **ollama:** add "thinking" filter with customizable option ([#281](https://github.com/diillson/chatcli/issues/281)) ([#282](https://github.com/diillson/chatcli/issues/282)) ([b1a649b](https://github.com/diillson/chatcli/commit/b1a649bf4d8ad890b9e9255bb4b49190d2f12774))
* **operator:** add agentic AI remediation and PostMortem CRD ([#567](https://github.com/diillson/chatcli/issues/567)) ([b091220](https://github.com/diillson/chatcli/commit/b09122010363e555860d4a10afd7dacc79b2533f))
* **operator:** add missing COPY directives for channels and web packages in Dockerfile ([#637](https://github.com/diillson/chatcli/issues/637)) ([d3d9a10](https://github.com/diillson/chatcli/commit/d3d9a10af23e637afd2665adfda9e511874f02ea))
* **operator:** add remediation intelligence with runbook-first flow, K8s context enrichment and retry re-analysis ([#563](https://github.com/diillson/chatcli/issues/563)) ([a7403a8](https://github.com/diillson/chatcli/commit/a7403a84c7f4042d2f43c0ddb82915b57b204348))
* **operator:** correct GOOGLE_AI_API_KEY to GOOGLEAI_API_KEY ([#648](https://github.com/diillson/chatcli/issues/648)) ([90c08b8](https://github.com/diillson/chatcli/commit/90c08b8ced02a4992511cbaa8b535af559146975))
* **operator:** Helm image tag, REST API field mappings, and dashboard display ([#650](https://github.com/diillson/chatcli/issues/650)) ([e15817a](https://github.com/diillson/chatcli/commit/e15817a1cb597c443ec7597d725c59a5bed1d972))
* **operator:** PostMortem standard mode, dashboard overview, audit trail, model lowercase, sortable tables ([#659](https://github.com/diillson/chatcli/issues/659)) ([9ef5c2c](https://github.com/diillson/chatcli/commit/9ef5c2c0f6e29d7694569248bf2654cc5eab1807))
* **operator:** regenerate deepcopy and fix Docker build errors ([#639](https://github.com/diillson/chatcli/issues/639)) ([d344b88](https://github.com/diillson/chatcli/commit/d344b88f2556bbbf6a49e106a0c86fc4b430f27a))
* **operator:** rename RBACManager ClusterRoles to avoid Helm name collision ([#652](https://github.com/diillson/chatcli/issues/652)) ([fd42576](https://github.com/diillson/chatcli/commit/fd4257667d02876779338d6281f3784134e8857b))
* **operator:** replace wildcard RBAC in superadmin role with explicit resources ([#654](https://github.com/diillson/chatcli/issues/654)) ([c483d01](https://github.com/diillson/chatcli/commit/c483d0170be1e842acbd2d610be9a02234eb6ecc))
* **operator:** resolve controller name collision and RBAC gaps blocking startup ([#645](https://github.com/diillson/chatcli/issues/645)) ([faa0e72](https://github.com/diillson/chatcli/commit/faa0e7250ceb06e5710593b1f1f8480999f55a14))
* **operator:** resolve LLM provider from Instance CR instead of hardcoding ([#569](https://github.com/diillson/chatcli/issues/569)) ([f103f05](https://github.com/diillson/chatcli/commit/f103f059a1111f38beef98414013c0166785f73b))
* **operator:** resolve RBAC escalation, readonly fs, gRPC keepalive, CRD schema and naming bugs    ([#561](https://github.com/diillson/chatcli/issues/561)) ([f27c319](https://github.com/diillson/chatcli/commit/f27c319096e72978862c5778f45b786a1adc564e))
* **operator:** stop false-positive remediation loop and enrich AI context ([#571](https://github.com/diillson/chatcli/issues/571)) ([a78030d](https://github.com/diillson/chatcli/commit/a78030db9be69bd8ab9a1b17bec097f3bc9097b9))
* **operator:** use ClusterRole when watcher targets are in different namespace than Instance ([#656](https://github.com/diillson/chatcli/issues/656)) ([4b3236b](https://github.com/diillson/chatcli/commit/4b3236b572598263f4355ee7ee2a7deeae569455))
* **persona:** add project-level agent/skill precedence and activate SetProjectDir ([#580](https://github.com/diillson/chatcli/issues/580)) ([e4d5f10](https://github.com/diillson/chatcli/commit/e4d5f10ae9e69e3ee7db9f4ac9d002e9ae1baba5))
* **plugins-examples:** add `chatcli-docs-flatten` plugin for Markdown processing and chunk generation ([#373](https://github.com/diillson/chatcli/issues/373)) ([#374](https://github.com/diillson/chatcli/issues/374)) ([0e0a780](https://github.com/diillson/chatcli/commit/0e0a780251b454ce711824301748317ff0f8d286))
* **plugins-examples:** enhance `chatcli-docs-flatten` with schema generation, better glob matching, and improved CLI ([#382](https://github.com/diillson/chatcli/issues/382)) ([#383](https://github.com/diillson/chatcli/issues/383)) ([081b716](https://github.com/diillson/chatcli/commit/081b71624c97296f1a9acaccc79ad8e82dca69bc))
* **plugins-examples:** enhance `chatcli-kind` with improved registry handling and custom Nginx cert-gen options ([#370](https://github.com/diillson/chatcli/issues/370)) ([#371](https://github.com/diillson/chatcli/issues/371)) ([db4a43e](https://github.com/diillson/chatcli/commit/db4a43e27a99aa27828e6989d340740d7ecb8afd))
* **plugins-examples:** enhance chatcli-kind with private registry support and Istio improvements ([#367](https://github.com/diillson/chatcli/issues/367)) ([#368](https://github.com/diillson/chatcli/issues/368)) ([c4d36e3](https://github.com/diillson/chatcli/commit/c4d36e3d2f686da0e5b375226c834894845099a9))
* **plugins-examples:** extend chatcli-docs-flatten with Git integration and additional output formats ([#379](https://github.com/diillson/chatcli/issues/379)) ([#380](https://github.com/diillson/chatcli/issues/380)) ([de6d5db](https://github.com/diillson/chatcli/commit/de6d5db1285ccb0d6a3b29f97f2fa3f0cfd3da18))
* **plugins-examples:** introduce extensive Pulumi-based `chatcli-k8s-cloud-refactor` example ([#365](https://github.com/diillson/chatcli/issues/365)) ([d182a45](https://github.com/diillson/chatcli/commit/d182a4529deaaff1ea508879d09c63168470bbfd))
* **plugins:** add new `[@kind](https://github.com/kind)` plugin example for Kubernetes cluster management ([#346](https://github.com/diillson/chatcli/issues/346)) ([#347](https://github.com/diillson/chatcli/issues/347)) ([14ffcd8](https://github.com/diillson/chatcli/commit/14ffcd893ff1c705e3bb00262a1749db7e418194))
* **plugins:** enhance `[@kind](https://github.com/kind)` plugin with new features and improved logging ([#349](https://github.com/diillson/chatcli/issues/349)) ([#350](https://github.com/diillson/chatcli/issues/350)) ([ba2a97f](https://github.com/diillson/chatcli/commit/ba2a97fdeb01a40ea470a3011a5bc468ad2c58ba))
* **plugins:** introduce `[@docker-clean](https://github.com/docker-clean)` plugin example for managing Docker assets ([#352](https://github.com/diillson/chatcli/issues/352)) ([#353](https://github.com/diillson/chatcli/issues/353)) ([53b5065](https://github.com/diillson/chatcli/commit/53b50653e503f49e8067e41afd855a9ca16f6dc6))
* **plugins:** reorganize and extend `chatcli-k8s-cloud` and `chatcli-kind` examples ([#358](https://github.com/diillson/chatcli/issues/358)) ([#359](https://github.com/diillson/chatcli/issues/359)) ([6d6a866](https://github.com/diillson/chatcli/commit/6d6a866f6aae5ffd74e16aa5d4df5ec3310bf51b))
* **postmortem:** retry Status().Update() on conflict with PostMortemReconciler ([#665](https://github.com/diillson/chatcli/issues/665)) ([77e190f](https://github.com/diillson/chatcli/commit/77e190f5f92fbe9607ab5df6a15bec6a35d241d4))
* **rbac:** grant Runbook CRD create/update/patch permissions to operator ([#565](https://github.com/diillson/chatcli/issues/565)) ([1eb6d04](https://github.com/diillson/chatcli/commit/1eb6d04dac20d364c5bbeaec4050637ced3a876d))
* revise command reference and enhance plugin examples ([#343](https://github.com/diillson/chatcli/issues/343)) ([#344](https://github.com/diillson/chatcli/issues/344)) ([34f6175](https://github.com/diillson/chatcli/commit/34f617561c2ad315b359b98d9f9ff4aa79629221))
* Rollback mensagem de systema para comandos api OPENAI ASSISTANT. ([f514a47](https://github.com/diillson/chatcli/commit/f514a47a96d15426f4fc8467964a27cea9b3d836))
* **security:** harden against shell injection, timing attacks, and infra misconfigs          ([#549](https://github.com/diillson/chatcli/issues/549)) ([f3c6566](https://github.com/diillson/chatcli/commit/f3c65669c4411012d16576a7b8b0739a78bfb821))
* **security:** prevent parallel progress display from corrupting security prompts ([#615](https://github.com/diillson/chatcli/issues/615)) ([9ed2cd3](https://github.com/diillson/chatcli/commit/9ed2cd3ab8fbc1033e4600798b211465fd01f1a4))
* teste fluxo de sync automático na develop. ([9fffa16](https://github.com/diillson/chatcli/commit/9fffa16523e455dcd6c541a1fd90227f18593c94))
* teste fluxo de sync automático na develop. ([80ac765](https://github.com/diillson/chatcli/commit/80ac765b8ee4571310e775d945a407c9861b2485))
* teste fluxo de sync automático na develop. ([ade51ec](https://github.com/diillson/chatcli/commit/ade51ecfdb01e6351ca5f3d001fb3af315092b29))
* teste fluxo de sync automático na develop. ([579c6f6](https://github.com/diillson/chatcli/commit/579c6f658b49c613661140ffab7cc7adb90bd02f))
* **tls:** resolve handshake failure when switching from OpenAI to ClaudeAI ([#598](https://github.com/diillson/chatcli/issues/598)) ([20f96bc](https://github.com/diillson/chatcli/commit/20f96bce5ce7e8726c7925b69ae7047d2adada42))
* **ui:** add live progress display for multi-agent parallel dispatch ([#613](https://github.com/diillson/chatcli/issues/613)) ([87ceab4](https://github.com/diillson/chatcli/commit/87ceab4fd64d3458c1ba37514367325701c0faf6))
* update default `ENV` value to `prod` in documentation and code. ([#625](https://github.com/diillson/chatcli/issues/625)) ([2451b5f](https://github.com/diillson/chatcli/commit/2451b5f7cf46f354cc38e0947593a82b1fc931da))
* update Dockerfiles to Go 1.25 matching go.mod requirement ([#555](https://github.com/diillson/chatcli/issues/555)) ([27d621f](https://github.com/diillson/chatcli/commit/27d621fe6b7c7e3df9f24ccae4ab1bfaddba8723))
* update hero image path and adjust CTA button URL in index.md ([#334](https://github.com/diillson/chatcli/issues/334)) ([#335](https://github.com/diillson/chatcli/issues/335)) ([732c746](https://github.com/diillson/chatcli/commit/732c746f5ce282145182e785e48da1e0ec4fbf04))
* Update message version. ([5f49fec](https://github.com/diillson/chatcli/commit/5f49fecf519837fb3602fce374d30f4ccbc5134f))
* Update message version. ([c69df28](https://github.com/diillson/chatcli/commit/c69df286153e87b0861a419a05e61d15cd890327))
* use `npm ci` for consistent installs and add package.json for ghpages dependencies ([#331](https://github.com/diillson/chatcli/issues/331)) ([#332](https://github.com/diillson/chatcli/issues/332)) ([745d3ac](https://github.com/diillson/chatcli/commit/745d3acd9b2a5e36a34fb16505c6193c074ac19c))
* **version:** correct update command to include 'v' prefix in version string ([518e88e](https://github.com/diillson/chatcli/commit/518e88e5064e835c01802a899dbc98ac3a74a4a1))
* **version:** correct update command to include 'v' prefix in version… ([5a09c42](https://github.com/diillson/chatcli/commit/5a09c426408e0abf026a3d9d8fe8aa054276271d))
* **version:** correct version output and align CLI/main integration ([#258](https://github.com/diillson/chatcli/issues/258)) ([#259](https://github.com/diillson/chatcli/issues/259)) ([06357d8](https://github.com/diillson/chatcli/commit/06357d8d5f36b4e9d19ce985929666cf8cd1d4fd))
* **version:** improve version detection and update prompts ([6ed8d2a](https://github.com/diillson/chatcli/commit/6ed8d2a5b0ec493c211b372dd8d8e0cbae4fb23e))
* **version:** improve version detection and update prompts ([e50be13](https://github.com/diillson/chatcli/commit/e50be1324de4e0c5822e631664c62910a429702d))
* **workflow:** add --raw flag to release prep workflow and bump model ([#502](https://github.com/diillson/chatcli/issues/502)) ([7c4ba2c](https://github.com/diillson/chatcli/commit/7c4ba2ce50ea9dac50735a4c6b70bf88be57dcec))
* **workflows:** restructure workflows for improved release management ([726e885](https://github.com/diillson/chatcli/commit/726e885e4aa3afa62bac822bebb6072ff7ab5929))
* **workflows:** restructure workflows for improved release management ([eedb138](https://github.com/diillson/chatcli/commit/eedb138210b8f8ba33e7eb5940326acd1795a5c4))
* **workflows:** streamline CI, PR, and release automation ([#293](https://github.com/diillson/chatcli/issues/293)) ([1003413](https://github.com/diillson/chatcli/commit/1003413945fb9d3928678a8cdd405f7bb7b1c25b))

## [1.79.0](https://github.com/diillson/chatcli/compare/v1.78.0...v1.79.0) (2026-03-22)


### Features

* **aiops:** AI Insights & Remediations API, dashboard views, and Helm chart version sync ([#669](https://github.com/diillson/chatcli/issues/669)) ([54fde90](https://github.com/diillson/chatcli/commit/54fde90bd5c8698999550814a08315843e40d59b))

## [1.78.0](https://github.com/diillson/chatcli/compare/v1.77.2...v1.78.0) (2026-03-22)


### Features

* **aiops:** AI Insights & Remediations API, dashboard views, and Helm chart version sync ([#669](https://github.com/diillson/chatcli/issues/669)) ([54fde90](https://github.com/diillson/chatcli/commit/54fde90bd5c8698999550814a08315843e40d59b))
* **aiops:** manual resolve for escalated incidents via API and dashboard ([#667](https://github.com/diillson/chatcli/issues/667)) ([5a0946c](https://github.com/diillson/chatcli/commit/5a0946cf7e5952e67f0c258d8df29e8e2e93b18f))

## [1.78.0](https://github.com/diillson/chatcli/compare/v1.77.2...v1.78.0) (2026-03-22)


### Features

* **aiops:** manual resolve for escalated incidents via API and dashboard ([#667](https://github.com/diillson/chatcli/issues/667)) ([5a0946c](https://github.com/diillson/chatcli/commit/5a0946cf7e5952e67f0c258d8df29e8e2e93b18f))

## [1.77.2](https://github.com/diillson/chatcli/compare/v1.77.1...v1.77.2) (2026-03-22)


### Bug Fixes

* **postmortem:** retry Status().Update() on conflict with PostMortemReconciler ([#665](https://github.com/diillson/chatcli/issues/665)) ([77e190f](https://github.com/diillson/chatcli/commit/77e190f5f92fbe9607ab5df6a15bec6a35d241d4))

## [1.77.1](https://github.com/diillson/chatcli/compare/v1.77.0...v1.77.1) (2026-03-22)


### Bug Fixes

* **aiops:** PostMortem population, Review/Close state, Audit filters ([#663](https://github.com/diillson/chatcli/issues/663)) ([8c704f8](https://github.com/diillson/chatcli/commit/8c704f83c1a0fab3c03832958034b9e0b39360c1))

## [1.77.0](https://github.com/diillson/chatcli/compare/v1.76.1...v1.77.0) (2026-03-22)


### Features

* **aiops:** expand remediation to all K8s workload types (54 actions) ([#661](https://github.com/diillson/chatcli/issues/661)) ([deee425](https://github.com/diillson/chatcli/commit/deee425f47cb60ff733f47c39c6912a9583580c9))

## [1.76.1](https://github.com/diillson/chatcli/compare/v1.76.0...v1.76.1) (2026-03-21)


### Bug Fixes

* **operator:** PostMortem standard mode, dashboard overview, audit trail, model lowercase, sortable tables ([#659](https://github.com/diillson/chatcli/issues/659)) ([9ef5c2c](https://github.com/diillson/chatcli/commit/9ef5c2c0f6e29d7694569248bf2654cc5eab1807))

## [1.76.0](https://github.com/diillson/chatcli/compare/v1.75.4...v1.76.0) (2026-03-21)


### Features

* **operator:** add provider fallback chain support to Instance CRD ([#658](https://github.com/diillson/chatcli/issues/658)) ([d27942f](https://github.com/diillson/chatcli/commit/d27942f9500cab020839a500d7fc6c5c72e06c8d))


### Bug Fixes

* **operator:** use ClusterRole when watcher targets are in different namespace than Instance ([#656](https://github.com/diillson/chatcli/issues/656)) ([4b3236b](https://github.com/diillson/chatcli/commit/4b3236b572598263f4355ee7ee2a7deeae569455))

## [1.75.4](https://github.com/diillson/chatcli/compare/v1.75.3...v1.75.4) (2026-03-21)


### Bug Fixes

* **operator:** replace wildcard RBAC in superadmin role with explicit resources ([#654](https://github.com/diillson/chatcli/issues/654)) ([c483d01](https://github.com/diillson/chatcli/commit/c483d0170be1e842acbd2d610be9a02234eb6ecc))

## [1.75.3](https://github.com/diillson/chatcli/compare/v1.75.2...v1.75.3) (2026-03-21)


### Bug Fixes

* **operator:** rename RBACManager ClusterRoles to avoid Helm name collision ([#652](https://github.com/diillson/chatcli/issues/652)) ([fd42576](https://github.com/diillson/chatcli/commit/fd4257667d02876779338d6281f3784134e8857b))

## [1.75.2](https://github.com/diillson/chatcli/compare/v1.75.1...v1.75.2) (2026-03-21)


### Bug Fixes

* **operator:** Helm image tag, REST API field mappings, and dashboard display ([#650](https://github.com/diillson/chatcli/issues/650)) ([e15817a](https://github.com/diillson/chatcli/commit/e15817a1cb597c443ec7597d725c59a5bed1d972))

## [1.75.1](https://github.com/diillson/chatcli/compare/v1.75.0...v1.75.1) (2026-03-21)


### Bug Fixes

* **operator:** correct GOOGLE_AI_API_KEY to GOOGLEAI_API_KEY ([#648](https://github.com/diillson/chatcli/issues/648)) ([90c08b8](https://github.com/diillson/chatcli/commit/90c08b8ced02a4992511cbaa8b535af559146975))

## [1.75.0](https://github.com/diillson/chatcli/compare/v1.74.0...v1.75.0) (2026-03-20)


### Features

* **operator:** add dedicated Helm chart for the AIOps operator ([#647](https://github.com/diillson/chatcli/issues/647)) ([9488263](https://github.com/diillson/chatcli/commit/9488263db9cf47f639928d574f1cc7d6602912d1))


### Bug Fixes

* **operator:** resolve controller name collision and RBAC gaps blocking startup ([#645](https://github.com/diillson/chatcli/issues/645)) ([faa0e72](https://github.com/diillson/chatcli/commit/faa0e7250ceb06e5710593b1f1f8480999f55a14))

## [1.74.0](https://github.com/diillson/chatcli/compare/v1.73.0...v1.74.0) (2026-03-20)


### Features

* **operator:** automatic rollback engine with structured snapshots ([#643](https://github.com/diillson/chatcli/issues/643)) ([541033f](https://github.com/diillson/chatcli/commit/541033fcf586ece156ce791964f393e4b1a70e90))

## [1.73.0](https://github.com/diillson/chatcli/compare/v1.72.2...v1.73.0) (2026-03-20)


### Features

* **operator:** advanced AIOps remediation engine with deep diagnostics ([#641](https://github.com/diillson/chatcli/issues/641)) ([159d2bd](https://github.com/diillson/chatcli/commit/159d2bd270f3cc32d9f614c6533fb7b66097836e))

## [1.72.2](https://github.com/diillson/chatcli/compare/v1.72.1...v1.72.2) (2026-03-20)


### Bug Fixes

* **operator:** regenerate deepcopy and fix Docker build errors ([#639](https://github.com/diillson/chatcli/issues/639)) ([d344b88](https://github.com/diillson/chatcli/commit/d344b88f2556bbbf6a49e106a0c86fc4b430f27a))

## [1.72.1](https://github.com/diillson/chatcli/compare/v1.72.0...v1.72.1) (2026-03-20)


### Bug Fixes

* **operator:** add missing COPY directives for channels and web packages in Dockerfile ([#637](https://github.com/diillson/chatcli/issues/637)) ([d3d9a10](https://github.com/diillson/chatcli/commit/d3d9a10af23e637afd2665adfda9e511874f02ea))

## [1.72.0](https://github.com/diillson/chatcli/compare/v1.71.0...v1.72.0) (2026-03-19)


### Features

* **operator:** AIOps Platform v2 — enterprise-grade incident management ([#635](https://github.com/diillson/chatcli/issues/635)) ([93f73da](https://github.com/diillson/chatcli/commit/93f73da8ec12ac30bfadf2f8ccf775be39f19c3f))

## [1.71.0](https://github.com/diillson/chatcli/compare/v1.70.2...v1.71.0) (2026-03-19)


### Features

* **providers:** add dynamic model listing from provider APIs with autocomplete ([#633](https://github.com/diillson/chatcli/issues/633)) ([a0bad4f](https://github.com/diillson/chatcli/commit/a0bad4f40b11445febbd1aca9c8158c9284ebde0))

## [1.70.2](https://github.com/diillson/chatcli/compare/v1.70.1...v1.70.2) (2026-03-19)


### Bug Fixes

* **bootstrap,copilot:** use detectProjectDir for bootstrap and fix nil response panic ([#631](https://github.com/diillson/chatcli/issues/631)) ([caff01d](https://github.com/diillson/chatcli/commit/caff01da49d061768feca63f2909f8bc89308d40))

## [1.70.1](https://github.com/diillson/chatcli/compare/v1.70.0...v1.70.1) (2026-03-18)


### Bug Fixes

* **memory:** check all profile fields before showing empty message ([#629](https://github.com/diillson/chatcli/issues/629)) ([9a2b769](https://github.com/diillson/chatcli/commit/9a2b769a2fcb58cec9c797b0dcaf2a1b31ec7e6e))

## [1.70.0](https://github.com/diillson/chatcli/compare/v1.69.1...v1.70.0) (2026-03-18)


### Features

* **memory:** overhaul memory system with structured storage, smart retrieval and compaction ([#627](https://github.com/diillson/chatcli/issues/627)) ([8c0b11e](https://github.com/diillson/chatcli/commit/8c0b11e49f8a6bd9e8efde421b497047fa594169))

## [1.69.1](https://github.com/diillson/chatcli/compare/v1.69.0...v1.69.1) (2026-03-17)


### Bug Fixes

* update default `ENV` value to `prod` in documentation and code. ([#625](https://github.com/diillson/chatcli/issues/625)) ([2451b5f](https://github.com/diillson/chatcli/commit/2451b5f7cf46f354cc38e0947593a82b1fc931da))

## [1.69.0](https://github.com/diillson/chatcli/compare/v1.68.5...v1.69.0) (2026-03-13)


### Features

* refactor/audit remediation complete ([#622](https://github.com/diillson/chatcli/issues/622)) ([c506d54](https://github.com/diillson/chatcli/commit/c506d543ab64ff37f8e9bb45500823a9f223a4f5))

## [1.68.5](https://github.com/diillson/chatcli/compare/v1.68.4...v1.68.5) (2026-03-13)


### Bug Fixes

* **auth:** add automatic OAuth token refresh and retry on 401 errors ([#620](https://github.com/diillson/chatcli/issues/620)) ([43ebbe9](https://github.com/diillson/chatcli/commit/43ebbe9686ac1461878dfcf71a99dcb2403af79e))

## [1.68.4](https://github.com/diillson/chatcli/compare/v1.68.3...v1.68.4) (2026-03-11)


### Bug Fixes

* **auth:** resolve Anthropic OAuth token exchange failures ([#618](https://github.com/diillson/chatcli/issues/618)) ([412cd44](https://github.com/diillson/chatcli/commit/412cd44aa23037334fd41340410c8f4d0388f50c))

## [1.68.3](https://github.com/diillson/chatcli/compare/v1.68.2...v1.68.3) (2026-03-08)


### Bug Fixes

* **security:** prevent parallel progress display from corrupting security prompts ([#615](https://github.com/diillson/chatcli/issues/615)) ([9ed2cd3](https://github.com/diillson/chatcli/commit/9ed2cd3ab8fbc1033e4600798b211465fd01f1a4))

## [1.68.2](https://github.com/diillson/chatcli/compare/v1.68.1...v1.68.2) (2026-03-07)


### Bug Fixes

* **ui:** add live progress display for multi-agent parallel dispatch ([#613](https://github.com/diillson/chatcli/issues/613)) ([87ceab4](https://github.com/diillson/chatcli/commit/87ceab4fd64d3458c1ba37514367325701c0faf6))

## [1.68.1](https://github.com/diillson/chatcli/compare/v1.68.0...v1.68.1) (2026-03-07)


### Bug Fixes

* **cli:** memory worker saving, rewind input, memory autocomplete, NOTHING_NEW filtering ([#611](https://github.com/diillson/chatcli/issues/611)) ([4b3ee3e](https://github.com/diillson/chatcli/commit/4b3ee3ef509fc44243686c29646db8cf9097fa25))

## [1.68.0](https://github.com/diillson/chatcli/compare/v1.67.0...v1.68.0) (2026-03-07)


### Features

* **config:** implement documented env vars for bootstrap, memory, and worker config ([#609](https://github.com/diillson/chatcli/issues/609)) ([1791aa0](https://github.com/diillson/chatcli/commit/1791aa015c0c6c2cf717ea2c4fc1416fc541f90f))

## [1.67.0](https://github.com/diillson/chatcli/compare/v1.66.0...v1.67.0) (2026-03-06)


### Features

* **core:** add memory system, conversation control, and context injection optimization ([#607](https://github.com/diillson/chatcli/issues/607)) ([c114fdc](https://github.com/diillson/chatcli/commit/c114fdc62eaf8b1572182d9fd476ca5c5b1590f2))

## [1.66.0](https://github.com/diillson/chatcli/compare/v1.65.6...v1.66.0) (2026-03-05)


### Features

* **core:** add provider fallback chain, native tool use, MCP, message bus, and deployment wiring ([#604](https://github.com/diillson/chatcli/issues/604)) ([6776394](https://github.com/diillson/chatcli/commit/67763943886e7f6fdf6dad0e6cb28ee7f76156b8))

## [1.65.6](https://github.com/diillson/chatcli/compare/v1.65.5...v1.65.6) (2026-03-03)


### Bug Fixes

* **chat:** improve mode context sharing, response spacing and stdin handling ([#602](https://github.com/diillson/chatcli/issues/602)) ([99e5314](https://github.com/diillson/chatcli/commit/99e5314bf2058b322f90a5bd61aea336572f2490))

## [1.65.5](https://github.com/diillson/chatcli/compare/v1.65.4...v1.65.5) (2026-03-03)


### Bug Fixes

* **agent:** replace SetReadDeadline with cross-platform stdin polling ([#600](https://github.com/diillson/chatcli/issues/600)) ([65aea94](https://github.com/diillson/chatcli/commit/65aea94c48d4886ad09fddca8e33a74a323ac2a8))

## [1.65.4](https://github.com/diillson/chatcli/compare/v1.65.3...v1.65.4) (2026-03-02)


### Bug Fixes

* **tls:** resolve handshake failure when switching from OpenAI to ClaudeAI ([#598](https://github.com/diillson/chatcli/issues/598)) ([20f96bc](https://github.com/diillson/chatcli/commit/20f96bce5ce7e8726c7925b69ae7047d2adada42))

## [1.65.3](https://github.com/diillson/chatcli/compare/v1.65.2...v1.65.3) (2026-03-02)


### Bug Fixes

* **http:** add HTTP/2 support to uTLS Chrome transport ([#596](https://github.com/diillson/chatcli/issues/596)) ([ef13739](https://github.com/diillson/chatcli/commit/ef1373975c6d70d1151096f3cded2a2b88384a39))

## [1.65.2](https://github.com/diillson/chatcli/compare/v1.65.1...v1.65.2) (2026-03-02)


### Bug Fixes

* **history:** add scoped history management with cross-mode context a… ([#593](https://github.com/diillson/chatcli/issues/593)) ([#594](https://github.com/diillson/chatcli/issues/594)) ([4d3b435](https://github.com/diillson/chatcli/commit/4d3b435d6c1da49d4a1d935bc98376e072ca3788))

## [1.65.1](https://github.com/diillson/chatcli/compare/v1.65.0...v1.65.1) (2026-03-01)


### Bug Fixes

* **coder:** fix truncated command in security check and raw XML tags in response card ([#590](https://github.com/diillson/chatcli/issues/590)) ([#591](https://github.com/diillson/chatcli/issues/591)) ([6e0e692](https://github.com/diillson/chatcli/commit/6e0e6920a780e5d3f61747d189e7af275550b0b3))

## [1.65.0](https://github.com/diillson/chatcli/compare/v1.64.0...v1.65.0) (2026-02-28)


### Features

* **session:** add interactive local/remote session routing when connected to server ([#587](https://github.com/diillson/chatcli/issues/587)) ([#588](https://github.com/diillson/chatcli/issues/588)) ([7d797f9](https://github.com/diillson/chatcli/commit/7d797f9696a610a77a4047285b9e003b0a3d5659))

## [1.64.0](https://github.com/diillson/chatcli/compare/v1.63.0...v1.64.0) (2026-02-28)


### Features

* parallel security policies, enhanced prompt UI, smart paste & keyboard navigation ([#585](https://github.com/diillson/chatcli/issues/585)) ([27bd66f](https://github.com/diillson/chatcli/commit/27bd66f7887212029c0646d51674fd44503fde03))

## [1.63.0](https://github.com/diillson/chatcli/compare/v1.62.1...v1.63.0) (2026-02-28)


### Features

* **agent:** add 6 specialized built-in agents and fix worker LLM client resolution ([#582](https://github.com/diillson/chatcli/issues/582)) ([4171930](https://github.com/diillson/chatcli/commit/4171930ef51d6302b83bd501928cf71dd0f56ddf))

## [1.62.1](https://github.com/diillson/chatcli/compare/v1.62.0...v1.62.1) (2026-02-27)


### Bug Fixes

* **persona:** add project-level agent/skill precedence and activate SetProjectDir ([#580](https://github.com/diillson/chatcli/issues/580)) ([e4d5f10](https://github.com/diillson/chatcli/commit/e4d5f10ae9e69e3ee7db9f4ac9d002e9ae1baba5))

## [1.62.0](https://github.com/diillson/chatcli/compare/v1.61.0...v1.62.0) (2026-02-27)


### Features

* **agent:** custom persona agents as dispatchable workers + orchestration improvements ([#578](https://github.com/diillson/chatcli/issues/578)) ([a2cc35a](https://github.com/diillson/chatcli/commit/a2cc35a4ab48d85bf09154fe3641074c4da2a58d))

## [1.61.0](https://github.com/diillson/chatcli/compare/v1.60.0...v1.61.0) (2026-02-25)


### Features

* **agent:** add multi-agent orchestration system with parallel workers ([#576](https://github.com/diillson/chatcli/issues/576)) ([68fcb62](https://github.com/diillson/chatcli/commit/68fcb62494d2b371f690928501c517766490c26a))

## [1.60.0](https://github.com/diillson/chatcli/compare/v1.59.6...v1.60.0) (2026-02-25)


### Features

* remote resource discovery, builtin [@coder](https://github.com/coder) plugin, paste detection & Windows fixes ([#573](https://github.com/diillson/chatcli/issues/573)) ([cd979c7](https://github.com/diillson/chatcli/commit/cd979c7f9ca38c73b00fd904fe1dbd1fc6a7699b))

## [1.59.6](https://github.com/diillson/chatcli/compare/v1.59.5...v1.59.6) (2026-02-20)


### Bug Fixes

* **operator:** stop false-positive remediation loop and enrich AI context ([#571](https://github.com/diillson/chatcli/issues/571)) ([a78030d](https://github.com/diillson/chatcli/commit/a78030db9be69bd8ab9a1b17bec097f3bc9097b9))

## [1.59.5](https://github.com/diillson/chatcli/compare/v1.59.4...v1.59.5) (2026-02-19)


### Bug Fixes

* **operator:** resolve LLM provider from Instance CR instead of hardcoding ([#569](https://github.com/diillson/chatcli/issues/569)) ([f103f05](https://github.com/diillson/chatcli/commit/f103f059a1111f38beef98414013c0166785f73b))

## [1.59.4](https://github.com/diillson/chatcli/compare/v1.59.3...v1.59.4) (2026-02-19)


### Bug Fixes

* **operator:** add agentic AI remediation and PostMortem CRD ([#567](https://github.com/diillson/chatcli/issues/567)) ([b091220](https://github.com/diillson/chatcli/commit/b09122010363e555860d4a10afd7dacc79b2533f))

## [1.59.3](https://github.com/diillson/chatcli/compare/v1.59.2...v1.59.3) (2026-02-19)


### Bug Fixes

* **rbac:** grant Runbook CRD create/update/patch permissions to operator ([#565](https://github.com/diillson/chatcli/issues/565)) ([1eb6d04](https://github.com/diillson/chatcli/commit/1eb6d04dac20d364c5bbeaec4050637ced3a876d))

## [1.59.2](https://github.com/diillson/chatcli/compare/v1.59.1...v1.59.2) (2026-02-19)


### Bug Fixes

* **operator:** add remediation intelligence with runbook-first flow, K8s context enrichment and retry re-analysis ([#563](https://github.com/diillson/chatcli/issues/563)) ([a7403a8](https://github.com/diillson/chatcli/commit/a7403a84c7f4042d2f43c0ddb82915b57b204348))

## [1.59.1](https://github.com/diillson/chatcli/compare/v1.59.0...v1.59.1) (2026-02-18)


### Bug Fixes

* **operator:** resolve RBAC escalation, readonly fs, gRPC keepalive, CRD schema and naming bugs    ([#561](https://github.com/diillson/chatcli/issues/561)) ([f27c319](https://github.com/diillson/chatcli/commit/f27c319096e72978862c5778f45b786a1adc564e))

## [1.59.0](https://github.com/diillson/chatcli/compare/v1.58.0...v1.59.0) (2026-02-18)


### Features

* **grpc:** add keepalive, round-robin LB and headless Service for multi-replica support ([#559](https://github.com/diillson/chatcli/issues/559)) ([b829871](https://github.com/diillson/chatcli/commit/b829871c8dbb7b31561f9f3ab9bd004bf9f9907b))

## [1.58.0](https://github.com/diillson/chatcli/compare/v1.57.2...v1.58.0) (2026-02-17)


### Features

* **operator:** AIOps platform with autonomous remediation ([#557](https://github.com/diillson/chatcli/issues/557)) ([ec9d4ab](https://github.com/diillson/chatcli/commit/ec9d4ab50d1b809c1fbb309b0a9ead36ee1e3172))

## [1.57.2](https://github.com/diillson/chatcli/compare/v1.57.1...v1.57.2) (2026-02-16)


### Bug Fixes

* update Dockerfiles to Go 1.25 matching go.mod requirement ([#555](https://github.com/diillson/chatcli/issues/555)) ([27d621f](https://github.com/diillson/chatcli/commit/27d621fe6b7c7e3df9f24ccae4ab1bfaddba8723))

## [1.57.1](https://github.com/diillson/chatcli/compare/v1.57.0...v1.57.1) (2026-02-16)


### Bug Fixes

* add GHCR Docker image publishing and update image defaults ([#553](https://github.com/diillson/chatcli/issues/553)) ([f33f33e](https://github.com/diillson/chatcli/commit/f33f33eca981faaf3ab6666151434525519d0592))

## [1.57.0](https://github.com/diillson/chatcli/compare/v1.56.1...v1.57.0) (2026-02-16)


### Features

* multi-target K8s watcher with Prometheus scraping, Operator CRD, and Helm support ([#551](https://github.com/diillson/chatcli/issues/551)) ([60e2722](https://github.com/diillson/chatcli/commit/60e27228dbb66d073a38627ca1654c686fc80c3b))

## [1.56.1](https://github.com/diillson/chatcli/compare/v1.56.0...v1.56.1) (2026-02-15)


### Bug Fixes

* **security:** harden against shell injection, timing attacks, and infra misconfigs          ([#549](https://github.com/diillson/chatcli/issues/549)) ([f3c6566](https://github.com/diillson/chatcli/commit/f3c65669c4411012d16576a7b8b0739a78bfb821))

## [1.56.0](https://github.com/diillson/chatcli/compare/v1.55.0...v1.56.0) (2026-02-15)


### Features

* inject K8s watcher context into agent/coder modes and add interactive /watch start/stop ([#547](https://github.com/diillson/chatcli/issues/547)) ([8d92615](https://github.com/diillson/chatcli/commit/8d926157d3b54aea8a2dbcaa4cf894cc65776543))

## [1.55.0](https://github.com/diillson/chatcli/compare/v1.54.1...v1.55.0) (2026-02-15)


### Features

* add gRPC server mode, K8s watcher, and comprehensive documentation  ([#545](https://github.com/diillson/chatcli/issues/545)) ([76bc0b1](https://github.com/diillson/chatcli/commit/76bc0b11c564f0b8d98adc574a4b5f95f11a27ff))

## [1.54.1](https://github.com/diillson/chatcli/compare/v1.54.0...v1.54.1) (2026-02-14)


### Bug Fixes

* **auth:** update Anthropic OAuth flow with PKCE and scope adjustments ([#543](https://github.com/diillson/chatcli/issues/543)) ([b3b3e8f](https://github.com/diillson/chatcli/commit/b3b3e8f1ef1a7f66f5f37634b67935e35b685067))

## [1.54.0](https://github.com/diillson/chatcli/compare/v1.53.4...v1.54.0) (2026-02-14)


### Features

* **security:** enforce stricter file and directory permissions across CLI components ([#541](https://github.com/diillson/chatcli/issues/541)) ([4683b07](https://github.com/diillson/chatcli/commit/4683b0729ecb33b0af7e6252934ae516aa441ac9))

## [1.53.4](https://github.com/diillson/chatcli/compare/v1.53.3...v1.53.4) (2026-02-13)


### Bug Fixes

* **cli:** improve plugin installation handling for GitHub/GitLab URLs ([#539](https://github.com/diillson/chatcli/issues/539)) ([ea5e4fa](https://github.com/diillson/chatcli/commit/ea5e4fa882b2caf63a8a417cc4f7f90bdce95a4a))

## [1.53.3](https://github.com/diillson/chatcli/compare/v1.53.2...v1.53.3) (2026-02-12)


### Bug Fixes

* **cli/windows:** improve logger error handling and synchronous processing ([#537](https://github.com/diillson/chatcli/issues/537)) ([c65195d](https://github.com/diillson/chatcli/commit/c65195daefbb3e298ca86eb2070327e865b2a74d))

## [1.53.2](https://github.com/diillson/chatcli/compare/v1.53.1...v1.53.2) (2026-02-12)


### Bug Fixes

* **cli:** replace `bufio.Scanner` with buffered reader for improved stream handling ([#535](https://github.com/diillson/chatcli/issues/535)) ([a675e85](https://github.com/diillson/chatcli/commit/a675e8569f265df0c016ef7b4fcb2631207e04b4))

## [1.53.1](https://github.com/diillson/chatcli/compare/v1.53.0...v1.53.1) (2026-02-11)


### Bug Fixes

* **coder:** improve error handling, JSON compacting, and parsing logic in /coder mode ([#532](https://github.com/diillson/chatcli/issues/532)) ([#533](https://github.com/diillson/chatcli/issues/533)) ([e08451f](https://github.com/diillson/chatcli/commit/e08451f23f6d74c85a85fa8677f937763e6ea1cb))

## [1.53.0](https://github.com/diillson/chatcli/compare/v1.52.0...v1.53.0) (2026-02-09)


### Features

* **coder:** improve error handling, JSON compacting, and parsing logic in /coder mode ([#529](https://github.com/diillson/chatcli/issues/529)) ([#530](https://github.com/diillson/chatcli/issues/530)) ([bfb049b](https://github.com/diillson/chatcli/commit/bfb049b21bce7ae6c4caab9a8f26002cf41019a4))

## [1.52.0](https://github.com/diillson/chatcli/compare/v1.51.1...v1.52.0) (2026-02-09)


### Features

* **coder:** add project-specific policy files and enhanced coder mode customizations ([#526](https://github.com/diillson/chatcli/issues/526)) ([#527](https://github.com/diillson/chatcli/issues/527)) ([558af57](https://github.com/diillson/chatcli/commit/558af570e9799eb31a6db0eb1929658981c606d8))

## [1.51.1](https://github.com/diillson/chatcli/compare/v1.51.0...v1.51.1) (2026-02-07)


### Bug Fixes

* **coder:** clean JSON examples ([#523](https://github.com/diillson/chatcli/issues/523)) ([#524](https://github.com/diillson/chatcli/issues/524)) ([c78bd23](https://github.com/diillson/chatcli/commit/c78bd23e240804944e9e2dcca59946b0edf34782))

## [1.51.0](https://github.com/diillson/chatcli/compare/v1.50.3...v1.51.0) (2026-02-07)


### Features

* **coder:** production-ready [@coder](https://github.com/coder) and docs ([#520](https://github.com/diillson/chatcli/issues/520)) ([#521](https://github.com/diillson/chatcli/issues/521)) ([a5e7b69](https://github.com/diillson/chatcli/commit/a5e7b69e1db37ca462ac505e1791d4f9b4e2f1f6))

## [1.50.3](https://github.com/diillson/chatcli/compare/v1.50.2...v1.50.3) (2026-02-07)


### Bug Fixes

* **llm:** comment out cache control for text response in ClaudeAI client ([#517](https://github.com/diillson/chatcli/issues/517)) ([#518](https://github.com/diillson/chatcli/issues/518)) ([d2e4c97](https://github.com/diillson/chatcli/commit/d2e4c97c7856bf943917b5efda6c9432dcffee49))

## [1.50.2](https://github.com/diillson/chatcli/compare/v1.50.1...v1.50.2) (2026-02-07)


### Bug Fixes

* **llm:** update OAuth support for ClaudeAI client with streaming response handling ([#514](https://github.com/diillson/chatcli/issues/514)) ([#515](https://github.com/diillson/chatcli/issues/515)) ([0f66e4a](https://github.com/diillson/chatcli/commit/0f66e4a2c987d7a2493bce21a07f7878fb384c22))

## [1.50.1](https://github.com/diillson/chatcli/compare/v1.50.0...v1.50.1) (2026-02-07)


### Bug Fixes

* docs(auth): update documentation for OAuth authentication support ([#511](https://github.com/diillson/chatcli/issues/511)) ([#512](https://github.com/diillson/chatcli/issues/512)) ([7a2e3d6](https://github.com/diillson/chatcli/commit/7a2e3d6090f3641c420d3c54aa76acc21a1fd476))

## [1.50.0](https://github.com/diillson/chatcli/compare/v1.49.0...v1.50.0) (2026-02-07)


### Features

* **auth:** implement OAuth2 login flow for OpenAI Codex/GPT Plus with ChatGPT backend support ([#508](https://github.com/diillson/chatcli/issues/508)) ([#509](https://github.com/diillson/chatcli/issues/509)) ([599aee5](https://github.com/diillson/chatcli/commit/599aee5285f29f674e193c2f3e57edbd6fad5edb))

## [1.49.0](https://github.com/diillson/chatcli/compare/v1.48.2...v1.49.0) (2026-02-01)


### Features

* **cli:** remove outdated architecture and feature documentation ([#504](https://github.com/diillson/chatcli/issues/504)) ([#505](https://github.com/diillson/chatcli/issues/505)) ([8359aec](https://github.com/diillson/chatcli/commit/8359aecc52f03213a39c54aab409cee321995716))

## [1.48.2](https://github.com/diillson/chatcli/compare/v1.48.1...v1.48.2) (2026-01-28)


### Bug Fixes

* **workflow:** add --raw flag to release prep workflow and bump model ([#502](https://github.com/diillson/chatcli/issues/502)) ([7c4ba2c](https://github.com/diillson/chatcli/commit/7c4ba2ce50ea9dac50735a4c6b70bf88be57dcec))

## [1.48.1](https://github.com/diillson/chatcli/compare/v1.48.0...v1.48.1) (2026-01-28)


### Bug Fixes

* **cli,workflow:** add --raw flag, enforce tool-call syntax, and update release workflow togpt-5.2 ([#498](https://github.com/diillson/chatcli/issues/498)) ([000c61b](https://github.com/diillson/chatcli/commit/000c61b39acb32ff97456114745c9abb5763fc97))

## [1.48.0](https://github.com/diillson/chatcli/compare/v1.47.8...v1.48.0) (2026-01-28)


### Features

* **agent:** add Agents customizable feature and frontend-design skill with detailed UX principles and audit script, tokenizer to mode agent and coder ([#489](https://github.com/diillson/chatcli/issues/489)) ([#490](https://github.com/diillson/chatcli/issues/490)) ([71a2c9c](https://github.com/diillson/chatcli/commit/71a2c9c5f6e12f56a3bdb2336081a990ab333fa8))

## [1.47.8](https://github.com/diillson/chatcli/compare/v1.47.7...v1.47.8) (2026-01-24)


### Bug Fixes

* **cli:** refactor plugin execution with streaming support and enhance error handling ([#485](https://github.com/diillson/chatcli/issues/485)) ([#487](https://github.com/diillson/chatcli/issues/487)) ([fd8ae1f](https://github.com/diillson/chatcli/commit/fd8ae1f50e989bcff72d78da5dcbff01e1a4d538))

## [1.47.7](https://github.com/diillson/chatcli/compare/v1.47.6...v1.47.7) (2026-01-24)


### Bug Fixes

* **cli:** toolcall parser and terminal visuals ([#482](https://github.com/diillson/chatcli/issues/482)) ([#483](https://github.com/diillson/chatcli/issues/483)) ([4d67504](https://github.com/diillson/chatcli/commit/4d675047448e340497cedc67fef2012f652d609f))

## [1.47.6](https://github.com/diillson/chatcli/compare/v1.47.5...v1.47.6) (2026-01-24)


### Bug Fixes

* **cli:** improve terminal handling, ANSI reset logic, and add robust unit tests ([#479](https://github.com/diillson/chatcli/issues/479)) ([#480](https://github.com/diillson/chatcli/issues/480)) ([f0b6a19](https://github.com/diillson/chatcli/commit/f0b6a1966ff6c6b5ff75fd9bc407dc6b7990a2c2))

## [1.47.5](https://github.com/diillson/chatcli/compare/v1.47.4...v1.47.5) (2026-01-21)


### Bug Fixes

* **cli:** enhance argument sanitization and add normalization improvements ([#476](https://github.com/diillson/chatcli/issues/476)) ([#477](https://github.com/diillson/chatcli/issues/477)) ([9bf1ec4](https://github.com/diillson/chatcli/commit/9bf1ec46eed62dfc137d23019e9ddd3f8d0b7d83))

## [1.47.4](https://github.com/diillson/chatcli/compare/v1.47.3...v1.47.4) (2026-01-19)


### Bug Fixes

* **cli:** add support for customizable history file path and improve default paths ([#473](https://github.com/diillson/chatcli/issues/473)) ([#474](https://github.com/diillson/chatcli/issues/474)) ([1ac404d](https://github.com/diillson/chatcli/commit/1ac404dd386d3f7ac77ba5e2849d7efe9b027414))

## [1.47.3](https://github.com/diillson/chatcli/compare/v1.47.2...v1.47.3) (2026-01-19)


### Bug Fixes

* **cli:** improve executable validation and shell logic for cross-platform compatibility ([#470](https://github.com/diillson/chatcli/issues/470)) ([#471](https://github.com/diillson/chatcli/issues/471)) ([a00a581](https://github.com/diillson/chatcli/commit/a00a58104e6339622a9101d415e4152acfa2a08d))

## [1.47.2](https://github.com/diillson/chatcli/compare/v1.47.1...v1.47.2) (2026-01-18)


### Bug Fixes

* **cli:** correct escaping and trimming issues in argument parsing ([#467](https://github.com/diillson/chatcli/issues/467)) ([#468](https://github.com/diillson/chatcli/issues/468)) ([d23bf4d](https://github.com/diillson/chatcli/commit/d23bf4d1b6d3957e61d346d6ca720f2675a1a11e))

## [1.47.1](https://github.com/diillson/chatcli/compare/v1.47.0...v1.47.1) (2026-01-18)


### Bug Fixes

* **cli:** improve line continuation normalization and sanitize tool arguments ([#464](https://github.com/diillson/chatcli/issues/464)) ([#465](https://github.com/diillson/chatcli/issues/465)) ([4cd89c3](https://github.com/diillson/chatcli/commit/4cd89c3499b749d22c1b66e57532c386287098d9))

## [1.47.0](https://github.com/diillson/chatcli/compare/v1.46.1...v1.47.0) (2026-01-17)


### Features

* add task tracking system and Claude Sonnet 1M tokens beta support ([#461](https://github.com/diillson/chatcli/issues/461)) ([#462](https://github.com/diillson/chatcli/issues/462)) ([91203a1](https://github.com/diillson/chatcli/commit/91203a1d203f2256d2a0ed329c12f8161dc71137))

## [1.46.1](https://github.com/diillson/chatcli/compare/v1.46.0...v1.46.1) (2026-01-14)


### Bug Fixes

* **coderDoc:** update title and description for governance clarification ([#457](https://github.com/diillson/chatcli/issues/457)) ([#458](https://github.com/diillson/chatcli/issues/458)) ([00e1e56](https://github.com/diillson/chatcli/commit/00e1e5612f3eda02dcaf3bd6ff5513a56181f52a))

## [1.46.0](https://github.com/diillson/chatcli/compare/v1.45.0...v1.46.0) (2026-01-14)


### Features

* **coder:** add robust security and governance system for `/coder` mode ([#453](https://github.com/diillson/chatcli/issues/453)) ([#454](https://github.com/diillson/chatcli/issues/454)) ([a948055](https://github.com/diillson/chatcli/commit/a948055d27422dab55294228b634fde8c32b0e42))

## [1.45.0](https://github.com/diillson/chatcli/compare/v1.44.1...v1.45.0) (2026-01-08)


### Features

* **cli:** improve `/coder` mode behavior and enable batch tool execution ([#447](https://github.com/diillson/chatcli/issues/447)) ([#447](https://github.com/diillson/chatcli/issues/447)) ([#448](https://github.com/diillson/chatcli/issues/448)) ([0df3576](https://github.com/diillson/chatcli/commit/0df35761bd32f63a48e5ed4c30f73bd4715d1e77))

## [1.44.1](https://github.com/diillson/chatcli/compare/v1.44.0...v1.44.1) (2026-01-03)


### Bug Fixes

* **cli:** enforce single-line args in `/coder` mode tool calls ([#442](https://github.com/diillson/chatcli/issues/442)) ([#443](https://github.com/diillson/chatcli/issues/443)) ([3e5f3c7](https://github.com/diillson/chatcli/commit/3e5f3c7d3ad5128dfc5977e94ef20376c2fddc98))

## [1.44.0](https://github.com/diillson/chatcli/compare/v1.43.8...v1.44.0) (2026-01-02)


### Features

* **cli/docgen:** enhance documentation auto-generation and introduce `/coder` mode support ([#439](https://github.com/diillson/chatcli/issues/439)) ([#440](https://github.com/diillson/chatcli/issues/440)) ([b2961ec](https://github.com/diillson/chatcli/commit/b2961ec9d7abcf422b673d8d54ddea60e049d364))

## [1.43.8](https://github.com/diillson/chatcli/compare/v1.43.7...v1.43.8) (2025-12-31)


### Bug Fixes

* **cli:** improve context handling, parsing logic, and cancellation support ([#436](https://github.com/diillson/chatcli/issues/436)) ([#437](https://github.com/diillson/chatcli/issues/437)) ([a81a04f](https://github.com/diillson/chatcli/commit/a81a04f62cf68453b6c73865e7890c3b5230f2dc))

## [1.43.7](https://github.com/diillson/chatcli/compare/v1.43.6...v1.43.7) (2025-12-30)


### Bug Fixes

* **cli:** refactor agent mode to streamline logic and improve markdown handling ([#433](https://github.com/diillson/chatcli/issues/433)) ([#434](https://github.com/diillson/chatcli/issues/434)) ([ab439d6](https://github.com/diillson/chatcli/commit/ab439d6b3dff6198af84c09088c5ed2f67b82c36))

## [1.43.6](https://github.com/diillson/chatcli/compare/v1.43.5...v1.43.6) (2025-12-28)


### Bug Fixes

* **cli:** replace shlex with custom multiline parser for tool args handling ([#430](https://github.com/diillson/chatcli/issues/430)) ([#431](https://github.com/diillson/chatcli/issues/431)) ([144501e](https://github.com/diillson/chatcli/commit/144501eed2a2a7baa9a0a7d5f52fd933c959d3de))

## [1.43.5](https://github.com/diillson/chatcli/compare/v1.43.4...v1.43.5) (2025-12-28)


### Bug Fixes

* **cli:** refine coder mode prompts and plugin filtering rules ([#427](https://github.com/diillson/chatcli/issues/427)) ([#428](https://github.com/diillson/chatcli/issues/428)) ([cdd0b74](https://github.com/diillson/chatcli/commit/cdd0b744cc9eeba2a7ead55ab65daa4db631e8c5))

## [1.43.4](https://github.com/diillson/chatcli/compare/v1.43.3...v1.43.4) (2025-12-23)


### Bug Fixes

* **cli:** add HTML decoding and improved multiline command handling ([#424](https://github.com/diillson/chatcli/issues/424)) ([#425](https://github.com/diillson/chatcli/issues/425)) ([4951dbe](https://github.com/diillson/chatcli/commit/4951dbe4e75f29a3702324529affe1f4e7512d96))

## [1.43.3](https://github.com/diillson/chatcli/compare/v1.43.2...v1.43.3) (2025-12-20)


### Bug Fixes

* **cli:** clarify `--encoding base64` requirement in coder mode help text ([#421](https://github.com/diillson/chatcli/issues/421)) ([#422](https://github.com/diillson/chatcli/issues/422)) ([d45330c](https://github.com/diillson/chatcli/commit/d45330c7360c56d32f85162fef21ffc7a6c74c37))

## [1.43.2](https://github.com/diillson/chatcli/compare/v1.43.1...v1.43.2) (2025-12-20)


### Bug Fixes

* **cli:** improve handling of trailing backslashes in tool arguments ([#418](https://github.com/diillson/chatcli/issues/418)) ([488df78](https://github.com/diillson/chatcli/commit/488df78cee75b4f2167b8eb5110594bfd5aa6037))

## [1.43.1](https://github.com/diillson/chatcli/compare/v1.43.0...v1.43.1) (2025-12-19)


### Bug Fixes

* **cli:** add multiline tool args normalization and stricter validation in coder mode ([#414](https://github.com/diillson/chatcli/issues/414)) ([#415](https://github.com/diillson/chatcli/issues/415)) ([acc0717](https://github.com/diillson/chatcli/commit/acc0717f5a31e8a734b2a6cc5ff7fdb220b0f0b6))

## [1.43.0](https://github.com/diillson/chatcli/compare/v1.42.0...v1.43.0) (2025-12-19)


### Features

* **cli:** enhance coder mode with role-based context, stricter tool call validation, and execution profile management ([#411](https://github.com/diillson/chatcli/issues/411)) ([#412](https://github.com/diillson/chatcli/issues/412)) ([32de3b6](https://github.com/diillson/chatcli/commit/32de3b6e2b2134e8045d90e0024b43ecfe597ed4))

## [1.42.0](https://github.com/diillson/chatcli/compare/v1.41.1...v1.42.0) (2025-12-19)


### Features

* **cli:** add one-shot execution for coder mode and improve translations ([#407](https://github.com/diillson/chatcli/issues/407)) ([f335db7](https://github.com/diillson/chatcli/commit/f335db764f7d3ed3181abd658e1730016cf75aa7))

## [1.41.1](https://github.com/diillson/chatcli/compare/v1.41.0...v1.41.1) (2025-12-18)


### Bug Fixes

* **cli:** enforce reasoning step before tool execution in coder mode and improve error rendering ([#403](https://github.com/diillson/chatcli/issues/403)) ([#404](https://github.com/diillson/chatcli/issues/404)) ([7c90c6e](https://github.com/diillson/chatcli/commit/7c90c6e49aeabfee50d2f6fff333667293e1ba2a))

## [1.41.0](https://github.com/diillson/chatcli/compare/v1.40.0...v1.41.0) (2025-12-17)


### Features

* **plugins-examples:** enhance `chatcli-coder` with `exec` command improvements ([#400](https://github.com/diillson/chatcli/issues/400)) ([#401](https://github.com/diillson/chatcli/issues/401)) ([2f5100a](https://github.com/diillson/chatcli/commit/2f5100a04cc8fc756721894883b3becf2b678822))

## [1.40.0](https://github.com/diillson/chatcli/compare/v1.39.3...v1.40.0) (2025-12-10)


### Features

* **cli:** introduce coder mode and enhance agent UI ([#397](https://github.com/diillson/chatcli/issues/397)) ([#398](https://github.com/diillson/chatcli/issues/398)) ([19706c1](https://github.com/diillson/chatcli/commit/19706c1fdda11721f326e0bc749a1abfb0f90c0d))

## [1.39.3](https://github.com/diillson/chatcli/compare/v1.39.2...v1.39.3) (2025-12-04)


### Bug Fixes

* **chatcli-eks:** enhance Istio configuration and update plugin version ([#394](https://github.com/diillson/chatcli/issues/394)) ([#395](https://github.com/diillson/chatcli/issues/395)) ([54b4f23](https://github.com/diillson/chatcli/commit/54b4f231f49f8d8cbc6adbbcc35c82ba215dc68f))

## [1.39.2](https://github.com/diillson/chatcli/compare/v1.39.1...v1.39.2) (2025-11-29)


### Bug Fixes

* **chatcli-eks:** remove DynamoDB lock implementation and add Pulumi Cloud token support for non-interactive sessions ([#391](https://github.com/diillson/chatcli/issues/391)) ([#392](https://github.com/diillson/chatcli/issues/392)) ([cdc5c29](https://github.com/diillson/chatcli/commit/cdc5c29b00dc57822264c3971987063e5b234f84))

## [1.39.1](https://github.com/diillson/chatcli/compare/v1.39.0...v1.39.1) (2025-11-28)


### Bug Fixes

* docs(chatcli-eks): add Pulumi CLI installation instructions to README ([#388](https://github.com/diillson/chatcli/issues/388)) ([#389](https://github.com/diillson/chatcli/issues/389)) ([e960e5b](https://github.com/diillson/chatcli/commit/e960e5b531401db4336068a0353f534d9c79982b))

## [1.39.0](https://github.com/diillson/chatcli/compare/v1.38.14...v1.39.0) (2025-11-28)


### Features

* **plugins-examples:** add `chatcli-eks` plugin for EKS cluster deployment ([#385](https://github.com/diillson/chatcli/issues/385)) ([#386](https://github.com/diillson/chatcli/issues/386)) ([5fec508](https://github.com/diillson/chatcli/commit/5fec5083d7b07a4be3dd9a7756f5b6106b78271a))

## [1.38.14](https://github.com/diillson/chatcli/compare/v1.38.13...v1.38.14) (2025-11-22)


### Bug Fixes

* **plugins-examples:** enhance `chatcli-docs-flatten` with schema generation, better glob matching, and improved CLI ([#382](https://github.com/diillson/chatcli/issues/382)) ([#383](https://github.com/diillson/chatcli/issues/383)) ([081b716](https://github.com/diillson/chatcli/commit/081b71624c97296f1a9acaccc79ad8e82dca69bc))

## [1.38.13](https://github.com/diillson/chatcli/compare/v1.38.12...v1.38.13) (2025-11-21)


### Bug Fixes

* **plugins-examples:** extend chatcli-docs-flatten with Git integration and additional output formats ([#379](https://github.com/diillson/chatcli/issues/379)) ([#380](https://github.com/diillson/chatcli/issues/380)) ([de6d5db](https://github.com/diillson/chatcli/commit/de6d5db1285ccb0d6a3b29f97f2fa3f0cfd3da18))

## [1.38.12](https://github.com/diillson/chatcli/compare/v1.38.11...v1.38.12) (2025-11-21)


### Bug Fixes

* **cli:** ensure terminal state is reset after plugin installation confirmation ([#376](https://github.com/diillson/chatcli/issues/376)) ([#377](https://github.com/diillson/chatcli/issues/377)) ([097fdca](https://github.com/diillson/chatcli/commit/097fdca55770f1ff2cae6d0eb886423961fb6ff1))

## [1.38.11](https://github.com/diillson/chatcli/compare/v1.38.10...v1.38.11) (2025-11-21)


### Bug Fixes

* **plugins-examples:** add `chatcli-docs-flatten` plugin for Markdown processing and chunk generation ([#373](https://github.com/diillson/chatcli/issues/373)) ([#374](https://github.com/diillson/chatcli/issues/374)) ([0e0a780](https://github.com/diillson/chatcli/commit/0e0a780251b454ce711824301748317ff0f8d286))

## [1.38.10](https://github.com/diillson/chatcli/compare/v1.38.9...v1.38.10) (2025-11-20)


### Bug Fixes

* **plugins-examples:** enhance `chatcli-kind` with improved registry handling and custom Nginx cert-gen options ([#370](https://github.com/diillson/chatcli/issues/370)) ([#371](https://github.com/diillson/chatcli/issues/371)) ([db4a43e](https://github.com/diillson/chatcli/commit/db4a43e27a99aa27828e6989d340740d7ecb8afd))

## [1.38.9](https://github.com/diillson/chatcli/compare/v1.38.8...v1.38.9) (2025-11-19)


### Bug Fixes

* **plugins-examples:** enhance chatcli-kind with private registry support and Istio improvements ([#367](https://github.com/diillson/chatcli/issues/367)) ([#368](https://github.com/diillson/chatcli/issues/368)) ([c4d36e3](https://github.com/diillson/chatcli/commit/c4d36e3d2f686da0e5b375226c834894845099a9))

## [1.38.8](https://github.com/diillson/chatcli/compare/v1.38.7...v1.38.8) (2025-11-17)


### Bug Fixes

* **plugins-examples:** introduce extensive Pulumi-based `chatcli-k8s-cloud-refactor` example ([#365](https://github.com/diillson/chatcli/issues/365)) ([d182a45](https://github.com/diillson/chatcli/commit/d182a4529deaaff1ea508879d09c63168470bbfd))

## [1.38.7](https://github.com/diillson/chatcli/compare/v1.38.6...v1.38.7) (2025-11-17)


### Bug Fixes

* **docs-plugins:** improve formatting and provide code block examples in `agentic-plugins.md` ([#361](https://github.com/diillson/chatcli/issues/361)) ([#362](https://github.com/diillson/chatcli/issues/362)) ([a3f599f](https://github.com/diillson/chatcli/commit/a3f599fca10e66e908d8ec87ce80dad5da4bc7cc))

## [1.38.6](https://github.com/diillson/chatcli/compare/v1.38.5...v1.38.6) (2025-11-17)


### Bug Fixes

* **plugins:** reorganize and extend `chatcli-k8s-cloud` and `chatcli-kind` examples ([#358](https://github.com/diillson/chatcli/issues/358)) ([#359](https://github.com/diillson/chatcli/issues/359)) ([6d6a866](https://github.com/diillson/chatcli/commit/6d6a866f6aae5ffd74e16aa5d4df5ec3310bf51b))

## [1.38.5](https://github.com/diillson/chatcli/compare/v1.38.4...v1.38.5) (2025-11-12)


### Bug Fixes

* **cli:** improve context subcommand autocompletions and flag handling ([#355](https://github.com/diillson/chatcli/issues/355)) ([#356](https://github.com/diillson/chatcli/issues/356)) ([14b7f36](https://github.com/diillson/chatcli/commit/14b7f36c65d60abfee5c8684dcd86196574df9c0))

## [1.38.4](https://github.com/diillson/chatcli/compare/v1.38.3...v1.38.4) (2025-11-11)


### Bug Fixes

* **plugins:** introduce `[@docker-clean](https://github.com/docker-clean)` plugin example for managing Docker assets ([#352](https://github.com/diillson/chatcli/issues/352)) ([#353](https://github.com/diillson/chatcli/issues/353)) ([53b5065](https://github.com/diillson/chatcli/commit/53b50653e503f49e8067e41afd855a9ca16f6dc6))

## [1.38.3](https://github.com/diillson/chatcli/compare/v1.38.2...v1.38.3) (2025-11-11)


### Bug Fixes

* **plugins:** enhance `[@kind](https://github.com/kind)` plugin with new features and improved logging ([#349](https://github.com/diillson/chatcli/issues/349)) ([#350](https://github.com/diillson/chatcli/issues/350)) ([ba2a97f](https://github.com/diillson/chatcli/commit/ba2a97fdeb01a40ea470a3011a5bc468ad2c58ba))

## [1.38.2](https://github.com/diillson/chatcli/compare/v1.38.1...v1.38.2) (2025-11-10)


### Bug Fixes

* **plugins:** add new `[@kind](https://github.com/kind)` plugin example for Kubernetes cluster management ([#346](https://github.com/diillson/chatcli/issues/346)) ([#347](https://github.com/diillson/chatcli/issues/347)) ([14ffcd8](https://github.com/diillson/chatcli/commit/14ffcd893ff1c705e3bb00262a1749db7e418194))

## [1.38.1](https://github.com/diillson/chatcli/compare/v1.38.0...v1.38.1) (2025-11-09)


### Bug Fixes

* revise command reference and enhance plugin examples ([#343](https://github.com/diillson/chatcli/issues/343)) ([#344](https://github.com/diillson/chatcli/issues/344)) ([34f6175](https://github.com/diillson/chatcli/commit/34f617561c2ad315b359b98d9f9ff4aa79629221))

## [1.38.0](https://github.com/diillson/chatcli/compare/v1.37.0...v1.38.0) (2025-11-09)


### Features

* Implement Agentic AI Engine and Extensible Plugin System  ([#340](https://github.com/diillson/chatcli/issues/340)) ([#341](https://github.com/diillson/chatcli/issues/341)) ([cc6cbde](https://github.com/diillson/chatcli/commit/cc6cbde8584ddf2f15f671d28b24d97eef4e4029))

## [1.37.0](https://github.com/diillson/chatcli/compare/v1.36.2...v1.37.0) (2025-11-05)


### Features

* **docs:** expand ChatCLI documentation with recipes, cookbook index, and advanced workflows ([#337](https://github.com/diillson/chatcli/issues/337)) ([#338](https://github.com/diillson/chatcli/issues/338)) ([97ff013](https://github.com/diillson/chatcli/commit/97ff013b9b4e27bc53453eb9e4ff5da0245b0bd5))

## [1.36.2](https://github.com/diillson/chatcli/compare/v1.36.1...v1.36.2) (2025-11-05)


### Bug Fixes

* update hero image path and adjust CTA button URL in index.md ([#334](https://github.com/diillson/chatcli/issues/334)) ([#335](https://github.com/diillson/chatcli/issues/335)) ([732c746](https://github.com/diillson/chatcli/commit/732c746f5ce282145182e785e48da1e0ec4fbf04))

## [1.36.1](https://github.com/diillson/chatcli/compare/v1.36.0...v1.36.1) (2025-11-05)


### Bug Fixes

* use `npm ci` for consistent installs and add package.json for ghpages dependencies ([#331](https://github.com/diillson/chatcli/issues/331)) ([#332](https://github.com/diillson/chatcli/issues/332)) ([745d3ac](https://github.com/diillson/chatcli/commit/745d3acd9b2a5e36a34fb16505c6193c074ac19c))

## [1.36.0](https://github.com/diillson/chatcli/compare/v1.35.0...v1.36.0) (2025-11-05)


### Features

* update create document gihubpages. ([#328](https://github.com/diillson/chatcli/issues/328)) ([#329](https://github.com/diillson/chatcli/issues/329)) ([a1a5807](https://github.com/diillson/chatcli/commit/a1a5807e5a6ce09f79d4293b5f1d14509ad1354d))

## [1.35.0](https://github.com/diillson/chatcli/compare/v1.34.0...v1.35.0) (2025-10-30)


### Features

* **cli:** add support for updating contexts and enhance context creation ([#325](https://github.com/diillson/chatcli/issues/325)) ([#326](https://github.com/diillson/chatcli/issues/326)) ([39e6100](https://github.com/diillson/chatcli/commit/39e610019a7bde471820a6b8e800abd088ff7028))

## [1.34.0](https://github.com/diillson/chatcli/compare/v1.33.0...v1.34.0) (2025-10-29)


### Features

* **cli:** add deep inspection support for contexts and enhance CLI suggestions ([#322](https://github.com/diillson/chatcli/issues/322)) ([#323](https://github.com/diillson/chatcli/issues/323)) ([8c522c9](https://github.com/diillson/chatcli/commit/8c522c9949f155b30677dafc92fc3cf2754b1e22))

## [1.33.0](https://github.com/diillson/chatcli/compare/v1.32.0...v1.33.0) (2025-10-29)


### Features

* **cli:** implement context management features and enhance dependencies ([#319](https://github.com/diillson/chatcli/issues/319)) ([#320](https://github.com/diillson/chatcli/issues/320)) ([f4705f3](https://github.com/diillson/chatcli/commit/f4705f318168eb87cc9b95c9c4bedb8c9c5fc413))

## [1.32.0](https://github.com/diillson/chatcli/compare/v1.31.2...v1.32.0) (2025-10-28)


### Features

* **cli:** add support for custom ignore patterns using .chatignore ([#316](https://github.com/diillson/chatcli/issues/316)) ([#317](https://github.com/diillson/chatcli/issues/317)) ([ff65d9e](https://github.com/diillson/chatcli/commit/ff65d9efbae92f75f740d25d524685f077a2907e))

## [1.31.2](https://github.com/diillson/chatcli/compare/v1.31.1...v1.31.2) (2025-10-21)


### Bug Fixes

* **assets:** add demo GIF for chat CLI ([#313](https://github.com/diillson/chatcli/issues/313)) ([#314](https://github.com/diillson/chatcli/issues/314)) ([8463955](https://github.com/diillson/chatcli/commit/8463955a2c38733bd8ee2b29bd18c80418cc0eb4))

## [1.31.1](https://github.com/diillson/chatcli/compare/v1.31.0...v1.31.1) (2025-10-20)


### Bug Fixes

* **cli:** add support for `--agent-id` flag and update docs/i18n for StackSpot integration ([#310](https://github.com/diillson/chatcli/issues/310)) ([#311](https://github.com/diillson/chatcli/issues/311)) ([d10c2a9](https://github.com/diillson/chatcli/commit/d10c2a9d9e885e42d72ad9f093f01033781f2514))

## [1.31.0](https://github.com/diillson/chatcli/compare/v1.30.0...v1.31.0) (2025-10-19)


### Features

* **i18n:** implement internationalization support and update error messages. ([#307](https://github.com/diillson/chatcli/issues/307)) ([#308](https://github.com/diillson/chatcli/issues/308)) ([386e213](https://github.com/diillson/chatcli/commit/386e2132d2c6777d6733d7e174d2f113b9351205))

## [1.30.0](https://github.com/diillson/chatcli/compare/v1.29.1...v1.30.0) (2025-10-14)


### Features

* **llm:** refactor realm handling and update StackSpot client configuration ([#304](https://github.com/diillson/chatcli/issues/304)) ([#305](https://github.com/diillson/chatcli/issues/305)) ([a1e490a](https://github.com/diillson/chatcli/commit/a1e490ab8e07102338f23062e5fb97f1bc9d70e5))

## [1.29.1](https://github.com/diillson/chatcli/compare/v1.29.0...v1.29.1) (2025-10-08)


### Bug Fixes

* **config:** remove init-based global config initialization ([#301](https://github.com/diillson/chatcli/issues/301)) ([#302](https://github.com/diillson/chatcli/issues/302)) ([d547ba6](https://github.com/diillson/chatcli/commit/d547ba64792b6c7b1e95cb111ca8889b922bf588))

## [1.29.0](https://github.com/diillson/chatcli/compare/v1.28.5...v1.29.0) (2025-10-08)


### Features

* **agent:** add comprehensive command validation and execution framework ([#298](https://github.com/diillson/chatcli/issues/298)) ([#299](https://github.com/diillson/chatcli/issues/299)) ([7c83e03](https://github.com/diillson/chatcli/commit/7c83e03c7c4b72750d3e48013fcf458262283d81))

## [1.28.5](https://github.com/diillson/chatcli/compare/v1.28.4...v1.28.5) (2025-10-01)


### Bug Fixes

* **catalog:** add support for Claude Sonnet 4.5 with extended context window and aliases ([#295](https://github.com/diillson/chatcli/issues/295)) ([#296](https://github.com/diillson/chatcli/issues/296)) ([a78fda5](https://github.com/diillson/chatcli/commit/a78fda51d03e864687eec33f5e721eee9b2481e6))

## [1.28.4](https://github.com/diillson/chatcli/compare/v1.28.3...v1.28.4) (2025-09-29)


### Bug Fixes

* **workflows:** streamline CI, PR, and release automation ([#293](https://github.com/diillson/chatcli/issues/293)) ([1003413](https://github.com/diillson/chatcli/commit/1003413945fb9d3928678a8cdd405f7bb7b1c25b))

## [1.28.3](https://github.com/diillson/chatcli/compare/v1.28.2...v1.28.3) (2025-09-28)


### Bug Fixes

* **agent:** prevent screen clearing issue in certain terminal providers by refining redraw logic ([#287](https://github.com/diillson/chatcli/issues/287)) ([#288](https://github.com/diillson/chatcli/issues/288)) ([dc575e5](https://github.com/diillson/chatcli/commit/dc575e5a0cb64eccff9ee65af1c08429a32145ca))

## [1.28.2](https://github.com/diillson/chatcli/compare/v1.28.1...v1.28.2) (2025-09-28)


### Bug Fixes

* **env:** temporarily disable environment variable check and update workflow secrets ([#284](https://github.com/diillson/chatcli/issues/284)) ([#285](https://github.com/diillson/chatcli/issues/285)) ([7303557](https://github.com/diillson/chatcli/commit/730355760baaf21312f31bbb8845f2f49163abe3))

## [1.28.1](https://github.com/diillson/chatcli/compare/v1.28.0...v1.28.1) (2025-09-27)


### Bug Fixes

* **ollama:** add "thinking" filter with customizable option ([#281](https://github.com/diillson/chatcli/issues/281)) ([#282](https://github.com/diillson/chatcli/issues/282)) ([b1a649b](https://github.com/diillson/chatcli/commit/b1a649bf4d8ad890b9e9255bb4b49190d2f12774))

## [1.28.0](https://github.com/diillson/chatcli/compare/v1.27.2...v1.28.0) (2025-09-22)


### Features

* **agent:** implement enhanced UI and commands for Agent Mode ([#278](https://github.com/diillson/chatcli/issues/278)) ([#279](https://github.com/diillson/chatcli/issues/279)) ([8c742ae](https://github.com/diillson/chatcli/commit/8c742ae628163cc64a993040cc256ccfc19b2641))

## [1.27.2](https://github.com/diillson/chatcli/compare/v1.27.1...v1.27.2) (2025-09-22)


### Bug Fixes

* **agent:** enhance security and customization for Agent Mode ([#276](https://github.com/diillson/chatcli/issues/276)) ([e546cae](https://github.com/diillson/chatcli/commit/e546cae274e392c4981256d06d6b7fcd53c817c9))

## [1.27.1](https://github.com/diillson/chatcli/compare/v1.27.0...v1.27.1) (2025-09-21)


### Bug Fixes

* **llm:** introduce retry logic and customizable backoff for API clients ([#270](https://github.com/diillson/chatcli/issues/270)) ([#271](https://github.com/diillson/chatcli/issues/271)) ([0c1fd67](https://github.com/diillson/chatcli/commit/0c1fd671bb5fc45a08c5c8d592231037713d2b1b))

## [1.27.0](https://github.com/diillson/chatcli/compare/v1.26.0...v1.27.0) (2025-09-20)


### Features

* **cli,llm:** implement override for max_tokens across clients and CLI ([#267](https://github.com/diillson/chatcli/issues/267)) ([#268](https://github.com/diillson/chatcli/issues/268)) ([9236384](https://github.com/diillson/chatcli/commit/9236384cf975bdfd1f3c729312a5e243df90c7fd))

## [1.26.0](https://github.com/diillson/chatcli/compare/v1.25.2...v1.26.0) (2025-09-18)


### Features

* **llm:** add Ollama provider with support for local models ([#264](https://github.com/diillson/chatcli/issues/264)) ([#265](https://github.com/diillson/chatcli/issues/265)) ([df4a847](https://github.com/diillson/chatcli/commit/df4a8475da5b8d22bf3597f8df7999937e277386))

## [1.25.2](https://github.com/diillson/chatcli/compare/v1.25.1...v1.25.2) (2025-09-15)


### Bug Fixes

* **cli:** add command flag suggestions and improve ENV log configuration ([#261](https://github.com/diillson/chatcli/issues/261)) ([#262](https://github.com/diillson/chatcli/issues/262)) ([d85f46f](https://github.com/diillson/chatcli/commit/d85f46fbffb43a80ed49cd9a169b4c08ed29a1a0))

## [1.25.1](https://github.com/diillson/chatcli/compare/v1.25.0...v1.25.1) (2025-09-15)


### Bug Fixes

* **version:** correct version output and align CLI/main integration ([#258](https://github.com/diillson/chatcli/issues/258)) ([#259](https://github.com/diillson/chatcli/issues/259)) ([06357d8](https://github.com/diillson/chatcli/commit/06357d8d5f36b4e9d19ce985929666cf8cd1d4fd))

## [1.25.0](https://github.com/diillson/chatcli/compare/v1.24.0...v1.25.0) (2025-09-15)


### Features

* **cli,llm:** dynamic max_tokens handling and enhanced command guide ([#256](https://github.com/diillson/chatcli/issues/256)) ([2dfe5ae](https://github.com/diillson/chatcli/commit/2dfe5aeb5573c80d587031fbaa3e5d4896faa7d2))

## [1.24.0](https://github.com/diillson/chatcli/compare/v1.23.0...v1.24.0) (2025-09-14)


### Features

* **llm:** integrate xAI provider with support for Grok models ([#248](https://github.com/diillson/chatcli/issues/248)) ([#249](https://github.com/diillson/chatcli/issues/249)) ([28b2269](https://github.com/diillson/chatcli/commit/28b2269051ecdd8a4dc09c1adf18afeb3aa42ca8))

## [1.23.0](https://github.com/diillson/chatcli/compare/v1.22.5...v1.23.0) (2025-09-13)


### Features

* **cli:** adiciona gerenciamento de sessões e geração de PR assistida por IA ([#246](https://github.com/diillson/chatcli/issues/246)) ([766e484](https://github.com/diillson/chatcli/commit/766e48421d3dce8ee9ba5e6b4a3c53f24a15440b))

## [1.22.5](https://github.com/diillson/chatcli/compare/v1.22.4...v1.22.5) (2025-09-11)


### Bug Fixes

* **cli:** Ensure command history is saved on graceful exit ([#237](https://github.com/diillson/chatcli/issues/237)) ([#238](https://github.com/diillson/chatcli/issues/238)) ([5931166](https://github.com/diillson/chatcli/commit/5931166369c4f45990abf659c92585777c1b69b2))

## [1.22.4](https://github.com/diillson/chatcli/compare/v1.22.3...v1.22.4) (2025-09-11)


### Bug Fixes

* **cli:** simplify dynamic header and footer formatting in AgentMode ([#234](https://github.com/diillson/chatcli/issues/234)) ([#235](https://github.com/diillson/chatcli/issues/235)) ([e5dea76](https://github.com/diillson/chatcli/commit/e5dea76d5ccbb35ef14b1e731beecd2ef0b397d9))

## [1.22.3](https://github.com/diillson/chatcli/compare/v1.22.2...v1.22.3) (2025-09-11)


### Bug Fixes

* **cli:** add build constraints for platform-specific signal files ([#231](https://github.com/diillson/chatcli/issues/231)) ([#232](https://github.com/diillson/chatcli/issues/232)) ([db6e1aa](https://github.com/diillson/chatcli/commit/db6e1aa707a7f518af8b700573858f250a3c6d82))

## [1.22.2](https://github.com/diillson/chatcli/compare/v1.22.1...v1.22.2) (2025-09-10)


### Bug Fixes

* **cli:** split `forceRefreshPrompt` by platform to improve compatibility ([#228](https://github.com/diillson/chatcli/issues/228)) ([#229](https://github.com/diillson/chatcli/issues/229)) ([74dd80f](https://github.com/diillson/chatcli/commit/74dd80f43e145bdece3b96487182a4a978df6529))

## [1.22.1](https://github.com/diillson/chatcli/compare/v1.22.0...v1.22.1) (2025-09-10)


### Bug Fixes

* **dependencies:** remove unused modules and migrate `syscall` to `x/sys/unix` in `cli/cli.go` ([#225](https://github.com/diillson/chatcli/issues/225)) ([#226](https://github.com/diillson/chatcli/issues/226)) ([de9f6c5](https://github.com/diillson/chatcli/commit/de9f6c5b6832c0331ad65f0c9703bd921b97576a))

## [1.22.0](https://github.com/diillson/chatcli/compare/v1.21.0...v1.22.0) (2025-09-10)


### Features

* **cli:** Enhance AgentMode UX and refactor input handling ([9e527ce](https://github.com/diillson/chatcli/commit/9e527ceb37a6ed23884aa7f3bba87668360eb870))

## [1.21.0](https://github.com/diillson/chatcli/compare/v1.20.1...v1.21.0) (2025-09-07)


### Features

* **multiline-remove:** rollback to v1.19.1 ([#217](https://github.com/diillson/chatcli/issues/217)) ([#218](https://github.com/diillson/chatcli/issues/218)) ([d1e4650](https://github.com/diillson/chatcli/commit/d1e465017506f55a50b0fc1341023a4204dc34ad))

## [1.19.1](https://github.com/diillson/chatcli/compare/v1.19.0...v1.19.1) (2025-09-06)


### Bug Fixes

* **agent:** Improve command parsing and resolve failing utility tests  ([#208](https://github.com/diillson/chatcli/issues/208)) ([#209](https://github.com/diillson/chatcli/issues/209)) ([ebc4a4c](https://github.com/diillson/chatcli/commit/ebc4a4cfe694b301643fe2e86d0a84b02ff88e21))

## [1.19.0](https://github.com/diillson/chatcli/compare/v1.18.1...v1.19.0) (2025-09-04)


### Features

* **cli:** add agent one-shot mode with auto-execution support ([#205](https://github.com/diillson/chatcli/issues/205)) ([#206](https://github.com/diillson/chatcli/issues/206)) ([9e90fbf](https://github.com/diillson/chatcli/commit/9e90fbfa0e916c05eed8df72a0467509605ed06b))

## [1.18.1](https://github.com/diillson/chatcli/compare/v1.18.0...v1.18.1) (2025-09-03)


### Bug Fixes

* (test_stackspot_client): add and enhance unit tests, refactor for configurability ([#203](https://github.com/diillson/chatcli/issues/203)) ([6f10eee](https://github.com/diillson/chatcli/commit/6f10eeedef497ad441039c9f33983f134cf78a7d))

## [1.18.0](https://github.com/diillson/chatcli/compare/v1.17.4...v1.18.0) (2025-09-03)


### Features

* **welcome/UnitTests:** improve test robustness by adding error check for form parsing ([#200](https://github.com/diillson/chatcli/issues/200)) ([43ec5d5](https://github.com/diillson/chatcli/commit/43ec5d5ab007aed659640321500933590a4e47d5))

## [1.17.4](https://github.com/diillson/chatcli/compare/v1.17.3...v1.17.4) (2025-08-26)


### Bug Fixes

* **license:** add license headers to all source files ([#192](https://github.com/diillson/chatcli/issues/192)) ([#193](https://github.com/diillson/chatcli/issues/193)) ([2d8242b](https://github.com/diillson/chatcli/commit/2d8242ba58c263ebcb98cef84b6f801428190a09))

## [1.17.3](https://github.com/diillson/chatcli/compare/v1.17.2...v1.17.3) (2025-08-26)


### Bug Fixes

* **ci:** comment out pull_request triggers in CI workflow ([ef9b160](https://github.com/diillson/chatcli/commit/ef9b160fdf94dc33d00974ef93afbb421435e75e))
* **ci:** comment out pull_request triggers in CI workflow ([70e4020](https://github.com/diillson/chatcli/commit/70e402089dfced492174a596dcaa5d2975c043ee))

## [1.17.2](https://github.com/diillson/chatcli/compare/v1.17.1...v1.17.2) (2025-08-26)


### Bug Fixes

* **ci:** comment out pull_request triggers in CI workflow ([c078896](https://github.com/diillson/chatcli/commit/c078896ef121d1b422ec328cfc85b3e90fe20d75))
* **ci:** comment out pull_request triggers in CI workflow ([19d7fb5](https://github.com/diillson/chatcli/commit/19d7fb58c5eb62c9f8f55f1be7ef92231239dc0d))
* **ci:** comment out pull_request triggers in CI workflow ([5658413](https://github.com/diillson/chatcli/commit/5658413ff2e6ca7a5ce98b283db52d8d5a387ff1))
* **ci:** comment out pull_request triggers in CI workflow ([bc43e5c](https://github.com/diillson/chatcli/commit/bc43e5cd54058baa258baf01dbffd7c5c17707c7))
* **ci:** comment out pull_request triggers in CI workflow ([8bd1953](https://github.com/diillson/chatcli/commit/8bd19535059f83493bbdf19b73c05f730f564fb6))
* **main:** update version comment for testing flow ([a679972](https://github.com/diillson/chatcli/commit/a679972efe02bd1459f627ce33f41f180e2599ca))
* **main:** update version comment for testing flow ([55b8fe9](https://github.com/diillson/chatcli/commit/55b8fe92ecec1ad4fb70670f9750cdede752cefa))
* **main:** update version comment for testing flow ([3436a77](https://github.com/diillson/chatcli/commit/3436a777bc3649b5cfd6c5be8226b30c1f153ed1))
* **main:** update version comment for testing flow ([e92c39c](https://github.com/diillson/chatcli/commit/e92c39cdbc5ccc978baa17804357edf9f66a803f))
* **workflows:** restructure workflows for improved release management ([726e885](https://github.com/diillson/chatcli/commit/726e885e4aa3afa62bac822bebb6072ff7ab5929))
* **workflows:** restructure workflows for improved release management ([eedb138](https://github.com/diillson/chatcli/commit/eedb138210b8f8ba33e7eb5940326acd1795a5c4))

## [1.17.1](https://github.com/diillson/chatcli/compare/v1.17.0...v1.17.1) (2025-08-24)


### Bug Fixes

* **fileCommand:** add progress tracking and file count during directo… ([0f7581e](https://github.com/diillson/chatcli/commit/0f7581e6c21869864caedf9aa883601c4fa4e703))
* **fileCommand:** add progress tracking and file count during directory scanning ([d04ebc2](https://github.com/diillson/chatcli/commit/d04ebc2a3dd8eed47de458d1aa660503e28f76ec))

## [1.17.0](https://github.com/diillson/chatcli/compare/v1.16.3...v1.17.0) (2025-08-21)


### Features

* **cli:** enhance cancel operation, model switching, and user contex… ([b44d604](https://github.com/diillson/chatcli/commit/b44d604d0dfe77c09c1980a3a1616205b3c5c236))
* **cli:** enhance cancel operation, model switching, and user context handling ([745624e](https://github.com/diillson/chatcli/commit/745624e0fa461b6d63ef5e4eb779ebd2f7fac34f))
* Enhance CLI Control, Agent Mode, and Cancellable Operations ([a6799f5](https://github.com/diillson/chatcli/commit/a6799f5952e2912ed0eaae730f883b54b7bf034c))

## [1.16.3](https://github.com/diillson/chatcli/compare/v1.16.2...v1.16.3) (2025-08-18)


### Bug Fixes

* **modeOneShot:** centralize one-shot handling in `HandleOneShotOrFatal` ([39466e0](https://github.com/diillson/chatcli/commit/39466e0bf16ec5bfb7f9ca2249090a4e35c5f0f0))
* **modeOneShot:** centralize one-shot handling in `HandleOneShotOrFatal` ([17cde1e](https://github.com/diillson/chatcli/commit/17cde1e3fc8b3ac12910b009f6eff28a1abdb224))
* **modeOneShot:** correct stdin example syntax in help message ([993b2ae](https://github.com/diillson/chatcli/commit/993b2ae39fc0a180ec6c9c7bcf5f2923ec27593c))
* **modeOneShot:** streamline input validation and error messaging ([a789298](https://github.com/diillson/chatcli/commit/a789298a36360f7d2bb711613bf4f4f5d07e1136))

## [1.16.2](https://github.com/diillson/chatcli/compare/v1.16.1...v1.16.2) (2025-08-18)


### Bug Fixes

* **modeOneShot:** normalize -p/--prompt flags without values in one-s… ([7ae143b](https://github.com/diillson/chatcli/commit/7ae143b767ca59c217477f69545054d84be57f7b))
* **modeOneShot:** normalize -p/--prompt flags without values in one-shot mode ([10e24da](https://github.com/diillson/chatcli/commit/10e24dafd8a3074f73a07549b1128af1e2e1f745))

## [1.16.1](https://github.com/diillson/chatcli/compare/v1.16.0...v1.16.1) (2025-08-18)


### Bug Fixes

* **modeOneshot:** extend one-shot mode to support stdin input ([999ccdd](https://github.com/diillson/chatcli/commit/999ccdd3d2e36543efb931e81cfca30712e956fb))
* **modeOneshot:** extend one-shot mode to support stdin input ([22acb64](https://github.com/diillson/chatcli/commit/22acb642b5d5f9b4e8c89696ffdc3bb341154cfd))

## [1.16.0](https://github.com/diillson/chatcli/compare/v1.15.0...v1.16.0) (2025-08-18)


### Features

* **cli:** add one-shot mode with prompt flags, provider, and model o… ([bc5b108](https://github.com/diillson/chatcli/commit/bc5b10819f873973302748134848a28b6a87fbb4))
* **cli:** add one-shot mode with prompt flags, provider, and model overrides ([8ff908e](https://github.com/diillson/chatcli/commit/8ff908e03557eaa09a414de406901285b6270cdb))

## [1.15.0](https://github.com/diillson/chatcli/compare/v1.14.1...v1.15.0) (2025-08-16)


### Features

* **cli:** add sensitive data sanitization and enhance configuration … ([66ece6a](https://github.com/diillson/chatcli/commit/66ece6a54e1742116cc1e4456cdfefad021ea5c8))
* **cli:** add sensitive data sanitization and enhance configuration commands ([6b6e9c1](https://github.com/diillson/chatcli/commit/6b6e9c1dbbf031956b117748b10ee7b67c932c58))

## [1.14.1](https://github.com/diillson/chatcli/compare/v1.14.0...v1.14.1) (2025-08-12)


### Bug Fixes

* **version:** correct update command to include 'v' prefix in version string ([518e88e](https://github.com/diillson/chatcli/commit/518e88e5064e835c01802a899dbc98ac3a74a4a1))
* **version:** correct update command to include 'v' prefix in version… ([5a09c42](https://github.com/diillson/chatcli/commit/5a09c426408e0abf026a3d9d8fe8aa054276271d))

## [1.14.0](https://github.com/diillson/chatcli/compare/v1.13.0...v1.14.0) (2025-08-12)


### Features

* refactor message building to avoid prompt duplication and add s… ([92a5c8b](https://github.com/diillson/chatcli/commit/92a5c8b284fe95bb4baa2841a001d57f0f8db5ac))
* refactor message building to avoid prompt duplication and add system-level instructions ([8f140b3](https://github.com/diillson/chatcli/commit/8f140b3035466595bbd6313459aa4627494908bc))


### Bug Fixes

* **gemini:** simplify max tokens assignment logic ([7ae5b9a](https://github.com/diillson/chatcli/commit/7ae5b9a8dc03679cc480a6077f145c0a77e28df8))
* **gemini:** simplify max tokens assignment logic ([954df53](https://github.com/diillson/chatcli/commit/954df532b847f26f1c0dfe7cb43013c1e3dd2f71))

## [1.13.0](https://github.com/diillson/chatcli/compare/v1.12.1...v1.13.0) (2025-08-12)


### Features

* add Google AI (Gemini) provider support and configuration options ([de71481](https://github.com/diillson/chatcli/commit/de7148104530deca8ec4fb26cb083d2b8f40cf51))
* add Google AI (Gemini) provider support and configuration options ([87dbec8](https://github.com/diillson/chatcli/commit/87dbec885058f3d24ad470e2e5e7782f388ea26b))


### Bug Fixes

* **gemini:** handle error when closing response body ([f2d2701](https://github.com/diillson/chatcli/commit/f2d2701b65239cbd8edd8686eecd802f4ae59d6a))
* **gemini:** handle error when closing response body ([14d6622](https://github.com/diillson/chatcli/commit/14d6622fc7c9ff1c43c0e4472930b210e6f7e9ff))

## [1.12.1](https://github.com/diillson/chatcli/compare/v1.12.0...v1.12.1) (2025-08-11)


### Bug Fixes

* **version:** improve version detection and update prompts ([6ed8d2a](https://github.com/diillson/chatcli/commit/6ed8d2a5b0ec493c211b372dd8d8e0cbae4fb23e))
* **version:** improve version detection and update prompts ([e50be13](https://github.com/diillson/chatcli/commit/e50be1324de4e0c5822e631664c62910a429702d))

## [1.12.0](https://github.com/diillson/chatcli/compare/v1.11.0...v1.12.0) (2025-08-09)


### Features

* add support for OpenAI Responses API and enhance configuration options ([334f96e](https://github.com/diillson/chatcli/commit/334f96edf2bff4a013962c21863e5f12e5a68182))
* introduce centralized catalog for model metadata and refactor LLM utilities ([811e00f](https://github.com/diillson/chatcli/commit/811e00ff201604ca08cb2f2b35c37e35713d4296))

## [1.11.0](https://github.com/diillson/chatcli/compare/v1.10.8...v1.11.0) (2025-08-09)


### Features

* enhance model handling and token limits for ClaudeAI and OpenAI ([6cd1548](https://github.com/diillson/chatcli/commit/6cd1548b330b587a3055677c47893d062956211b))
* enhance model handling and token limits for ClaudeAI and OpenAI ([62b5cce](https://github.com/diillson/chatcli/commit/62b5ccea671f82e78961fa6727dea5489c715ad5))

## [1.10.8](https://github.com/diillson/chatcli/compare/v1.10.7...v1.10.8) (2025-06-20)


### Bug Fixes

* melhorando o gestor de versão. ([15379aa](https://github.com/diillson/chatcli/commit/15379aa9cde99f52396c76173b73607277978263))

## [1.10.7](https://github.com/diillson/chatcli/compare/v1.10.6...v1.10.7) (2025-06-20)


### Bug Fixes

* Rollback mensagem de systema para comandos api OPENAI ASSISTANT. ([f514a47](https://github.com/diillson/chatcli/commit/f514a47a96d15426f4fc8467964a27cea9b3d836))

## [1.10.6](https://github.com/diillson/chatcli/compare/v1.10.5...v1.10.6) (2025-06-20)


### Bug Fixes

* teste fluxo de sync automático na develop. ([9fffa16](https://github.com/diillson/chatcli/commit/9fffa16523e455dcd6c541a1fd90227f18593c94))
* teste fluxo de sync automático na develop. ([80ac765](https://github.com/diillson/chatcli/commit/80ac765b8ee4571310e775d945a407c9861b2485))

## [1.10.5](https://github.com/diillson/chatcli/compare/v1.10.4...v1.10.5) (2025-06-20)


### Bug Fixes

* teste fluxo de sync automático na develop. ([ade51ec](https://github.com/diillson/chatcli/commit/ade51ecfdb01e6351ca5f3d001fb3af315092b29))
* teste fluxo de sync automático na develop. ([579c6f6](https://github.com/diillson/chatcli/commit/579c6f658b49c613661140ffab7cc7adb90bd02f))

## [1.10.4](https://github.com/diillson/chatcli/compare/v1.10.3...v1.10.4) (2025-06-20)


### Bug Fixes

* corrigindo erro no lint, nova linha redundante. ([d314362](https://github.com/diillson/chatcli/commit/d314362c9e63b358320d20d6e1416786c5d12870))
* nova mensagem de prompt para Assistante API OPENAI. ([19232d6](https://github.com/diillson/chatcli/commit/19232d6e9bc4da33ce86358911057bb71dfb39c7))

## [1.10.3](https://github.com/diillson/chatcli/compare/v1.10.2...v1.10.3) (2025-06-19)


### Bug Fixes

* Update message version. ([5f49fec](https://github.com/diillson/chatcli/commit/5f49fecf519837fb3602fce374d30f4ccbc5134f))
* Update message version. ([c69df28](https://github.com/diillson/chatcli/commit/c69df286153e87b0861a419a05e61d15cd890327))

## [1.10.2](https://github.com/diillson/chatcli/compare/v1.10.1...v1.10.2) (2025-06-19)


### Bug Fixes

* corrigir referências e fluxo do workflow de release ([ca9150e](https://github.com/diillson/chatcli/commit/ca9150e0bcc58ae6c7bfdc1883a7b48099641b82))
* corrigir referências e fluxo do workflow de release ([334d298](https://github.com/diillson/chatcli/commit/334d2988af29b569f0f50372da67339ab543d7c6))

## [1.10.1](https://github.com/diillson/chatcli/compare/v1.10.0...v1.10.1) (2025-06-19)


### Bug Fixes

* Melhorar comparação semântica de versões e gestão de recursos ([eed3722](https://github.com/diillson/chatcli/commit/eed3722fbbc218bfc4c5bbd2c5dc5d3d3f25dab0))

## [1.10.0](https://github.com/diillson/chatcli/compare/v1.9.0...v1.10.0) (2025-06-18)


### Features

* **lint:** depois de lint resolvido, removendo comentarios de debug ([b310bc1](https://github.com/diillson/chatcli/commit/b310bc1e25d53cf87cca7f6b9b5e84cf9846a8a8))
* **lint:** resolvendo lint sinalizado ([1e55571](https://github.com/diillson/chatcli/commit/1e55571a00afeeae31b6de24d30a16482dbe20f1))
* **version:** adiciona comando para verificar e exibir informações de versão ([5870eac](https://github.com/diillson/chatcli/commit/5870eac23dec47ea8fbed5de0ebbf5f20b6ebc98))
