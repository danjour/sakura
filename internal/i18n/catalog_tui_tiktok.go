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
	} {
		catalogs[EN][key] = text
	}
}
