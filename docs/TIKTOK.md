# TikTok mode (`/tiktok`)

The meme: while the agent works, a small portrait video panel plays in
the TUI footer. The moment the agent asks you something — a permission
prompt, an `ask_user` question, a spec review, any blocking modal — or
finishes and waits for input, playback **pauses** and the panel
disappears. Answer, the agent gets back to work, and the video resumes
where it stopped.

## Usage

```
/tiktok                              toggle on/off (playlist folder)
/tiktok <url> [<url>...]             download with yt-dlp, then play
/tiktok <file|folder> [...]          play local videos
/tiktok off                          turn off
```

Keys while the panel is visible (empty composer only — typing is never
stolen, and answering prompts always wins):

- `space` — pause/resume manually (panel stays, frame freezes)
- `n` / `p` — next / previous video
- `esc` — exit TikTok mode

## Where the videos come from

There is no TikTok feed, scraping, login, or cookies involved. The
"feed" is whatever you feed it:

1. **Playlist folder** — `<config>/sakura/tiktok/` (created on first
   `/tiktok`). Drop `.mp4`/`.mov`/`.webm`/`.mkv`/`.m4v`/`.avi`/`.gif`
   files there; they play in name order, looping.
2. **URLs** — `/tiktok https://www.tiktok.com/@user/video/123`
   downloads the video once with [yt-dlp](https://github.com/yt-dlp/yt-dlp)
   (must be on `PATH`) into `<config>/sakura/tiktok/cache/`, where it
   joins the playlist for future sessions. If a video requires login,
   yt-dlp will fail and Sakura says so — download it manually and drop
   it in the folder instead.
3. **Local paths** — files or folders (scanned recursively).

## Requirements and limitations

- **ffmpeg** on `PATH` is required to decode video. Without it,
  `/tiktok` explains and does nothing.
- **yt-dlp** on `PATH` is only needed for URL downloads.
- **No audio** in this version. Eyes only.
- Rendering is half-block truecolor ANSI (`▀` with fg/bg colors) at
  12 fps, center-cropped to portrait 9:16. That works in Windows
  Terminal, kitty, WezTerm, iTerm2 and plain xterm — no kitty/sixel
  graphics protocol needed. With `NO_COLOR`, frames render as
  luminance shades.
- Pausing kills the ffmpeg child and resumes with `-ss <offset>`, so
  no decoder runs while you are being asked something, and nothing
  leaks when you exit the mode or quit Sakura.
