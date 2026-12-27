package i18n

func init() {
	for key, text := range map[Key]string{
		"tui.commands.tiktok.description": "Vídeos enquanto trabalho.",
		"tui.tiktok.on":                   "📱 modo tiktok ligado (%d vídeo(s)) — o painel aparece enquanto eu trabalho e some quando eu pedir algo ou terminar. espaço pausa · n/p troca · esc sai. Sem áudio, é só pra olhar mesmo.",
		"tui.tiktok.off":                  "📱 modo tiktok desligado. De volta ao trabalho sério (mentira, nunca foi sério).",
		"tui.tiktok.empty":                "📱 modo tiktok sem vídeos é só um terminal triste. Jogue arquivos de vídeo em %s ou rode /tiktok <url-do-tiktok> (precisa do yt-dlp no PATH pra baixar).",
		"tui.tiktok.noFFmpeg":             "📱 sem ffmpeg no PATH eu não consigo decodificar vídeo nenhum. Instale o ffmpeg e tente de novo.",
		"tui.tiktok.noYtDlp":              "📱 pra baixar de URL eu uso o yt-dlp, que não está no PATH. Instale o yt-dlp ou passe arquivos/pasta locais: /tiktok <pasta>.",
		"tui.tiktok.downloading":          "📱 baixando %s com yt-dlp…",
		"tui.tiktok.downloaded":           "📱 baixado e na playlist: %s",
		"tui.tiktok.downloadFailed":       "📱 yt-dlp não conseguiu baixar %s (%s). Sem login/cookies por aqui: se o vídeo exige, baixe manualmente e jogue na pasta.",
		"tui.tiktok.badPath":              "📱 não achei vídeo em: %s",
		"tui.tiktok.allFailed":            "📱 nenhum vídeo da playlist decodificou (ffmpeg desistiu de todos). Modo tiktok desligado.",
		"tui.tiktok.title":                "📱 tiktok",
		"tui.tiktok.paused":               "pausado",
		"tui.tiktok.loading":              "carregando…",
		"tui.tiktok.hint":                 "espaço pausa · n/p troca · esc sai",
		"tui.tiktok.browserOn":            "📱 modo tiktok ligado (navegador, For You) — o painel aparece enquanto eu trabalho e some (pausando o vídeo) quando eu pedir algo ou terminar. espaço pausa · n/p troca · esc sai. Sem áudio.",
		"tui.tiktok.loginOpened":          "📱 abri uma janela do Chrome só pro TikTok: faça login lá, feche a janela e rode /tiktok. Sua senha fica só no navegador, eu nunca vejo.",
		"tui.tiktok.loginAlreadyOpen":     "📱 a janela de login do TikTok já está aberta. Faça login lá, feche a janela e rode /tiktok.",
		"tui.tiktok.loginCloseFirst":      "📱 feche a janela de login do TikTok primeiro (o perfil só abre em um Chrome por vez) e rode /tiktok de novo.",
		"tui.tiktok.noChrome":             "📱 não achei Chrome/Chromium/Edge/Brave pra abrir o navegador do TikTok. Instale um deles ou use a pasta de vídeos: /tiktok <pasta>.",
		"tui.tiktok.loginWall":            "📱 o TikTok pediu login no navegador embutido. Rode /tiktok login, entre na sua conta, feche a janela e ligue de novo.",
		"tui.tiktok.captcha":              "📱 o TikTok mostrou um captcha/verificação e eu não vou tentar burlar. Rode /tiktok login, resolva na janela visível, feche e ligue de novo.",
		"tui.tiktok.noVideo":              "📱 o feed abriu mas nenhum vídeo carregou. Pode ser login ou verificação: tente /tiktok login. Se persistir, /tiktok local usa a pasta de vídeos.",
		"tui.tiktok.browserFailed":        "📱 o navegador do TikTok não subiu (%s).",
		"tui.tiktok.browserFallback":      "📱 caí pra playlist local (%d vídeo(s)) pra não te deixar sem meme.",
		"tui.tiktok.forYou":               "for you",
	} {
		catalogs[PTBR][key] = text
	}
	for key, text := range map[Key]string{
		"tui.commands.tiktok.description": "Videos while I work.",
		"tui.tiktok.on":                   "📱 tiktok mode on (%d video(s)) — the panel shows while I work and hides when I ask you something or finish. space pauses · n/p skips · esc exits. No audio, eyes only.",
		"tui.tiktok.off":                  "📱 tiktok mode off. Back to serious work (lie, it never was).",
		"tui.tiktok.empty":                "📱 tiktok mode with no videos is just a sad terminal. Drop video files in %s or run /tiktok <tiktok-url> (needs yt-dlp on PATH to download).",
		"tui.tiktok.noFFmpeg":             "📱 without ffmpeg on PATH I can't decode any video. Install ffmpeg and try again.",
		"tui.tiktok.noYtDlp":              "📱 URL downloads use yt-dlp, which is not on PATH. Install yt-dlp or pass local files/a folder: /tiktok <folder>.",
		"tui.tiktok.downloading":          "📱 downloading %s with yt-dlp…",
		"tui.tiktok.downloaded":           "📱 downloaded and queued: %s",
		"tui.tiktok.downloadFailed":       "📱 yt-dlp could not download %s (%s). No login/cookies here: if the video needs them, download it manually and drop it in the folder.",
		"tui.tiktok.badPath":              "📱 no video found at: %s",
		"tui.tiktok.allFailed":            "📱 no playlist video decoded (ffmpeg gave up on all of them). Tiktok mode off.",
		"tui.tiktok.title":                "📱 tiktok",
		"tui.tiktok.paused":               "paused",
		"tui.tiktok.loading":              "loading…",
		"tui.tiktok.hint":                 "space pauses · n/p skips · esc exits",
		"tui.tiktok.browserOn":            "📱 tiktok mode on (browser, For You) — the panel shows while I work and hides (pausing the video) when I ask you something or finish. space pauses · n/p skips · esc exits. No audio.",
		"tui.tiktok.loginOpened":          "📱 opened a Chrome window just for TikTok: sign in there, close the window, then run /tiktok. Your password stays in the browser; I never see it.",
		"tui.tiktok.loginAlreadyOpen":     "📱 the TikTok login window is already open. Sign in there, close it, then run /tiktok.",
		"tui.tiktok.loginCloseFirst":      "📱 close the TikTok login window first (the profile only opens in one Chrome at a time), then run /tiktok again.",
		"tui.tiktok.noChrome":             "📱 no Chrome/Chromium/Edge/Brave found for the TikTok browser. Install one or use the video folder: /tiktok <folder>.",
		"tui.tiktok.loginWall":            "📱 TikTok asked for a login in the embedded browser. Run /tiktok login, sign in, close the window, and turn it on again.",
		"tui.tiktok.captcha":              "📱 TikTok showed a captcha/verification and I won't try to bypass it. Run /tiktok login, solve it in the visible window, close it, and turn it on again.",
		"tui.tiktok.noVideo":              "📱 the feed opened but no video loaded. It may be login or verification: try /tiktok login. If it persists, /tiktok local uses the video folder.",
		"tui.tiktok.browserFailed":        "📱 the TikTok browser failed to start (%s).",
		"tui.tiktok.browserFallback":      "📱 fell back to the local playlist (%d video(s)) so you don't go memeless.",
		"tui.tiktok.forYou":               "for you",
	} {
		catalogs[EN][key] = text
	}
}
