# TikTok mode (`/tiktok`)

The meme: while the agent works, a small portrait video panel plays in
the TUI footer. The moment the agent asks you something — a permission
prompt, an `ask_user` question, a spec review, any blocking modal — or
finishes and waits for input, playback **pauses** and the panel
disappears. Answer, the agent gets back to work, and the video resumes
where it stopped.

## Usage

```
/tiktok                              toggle on/off (browser feed if
                                     signed in, else playlist folder;
                                     opens the sign-in window when
                                     there is neither)
/tiktok login                        one-time sign-in window
/tiktok browser                      force the browser For You feed
/tiktok local                        force the playlist folder
/tiktok <url> [<url>...]             download with yt-dlp, then play
/tiktok <file|folder> [...]          play local videos
/tiktok subway                       show/hide Subway Surfers gameplay
                                     beside the video
/tiktok subway <url|file|folder>     use another side video
/tiktok off                          turn off
```

Keys while the panel is visible (empty composer only — typing is never
stolen, and answering prompts always wins):

- `space` — pause/resume manually (panel stays, frame freezes)
- `n` / `p` — next / previous video (in browser mode: next/previous
  in the feed)
- `esc` — exit TikTok mode

## Browser mode: the real For You feed

`/tiktok login` opens a **dedicated Chrome/Chromium profile** — used
only for TikTok, stored at `<config>/sakura/tiktok/browser-profile/` —
in a visible window. Sign in there once, close the window, and the
session persists in that profile. Sakura never sees, asks for, or
stores your password; it only reuses the profile directory.

After that, plain `/tiktok` prefers the browser: Sakura launches the
same profile **headless** on `tiktok.com/foryou`, captures frames over
CDP (`Page.startScreencast`, debug port on localhost only, ephemeral),
and renders them into the panel. The feed advances on its own when a
video ends; `n`/`p` send next/previous to the page. When the agent
asks you something or goes idle, the video is paused **in the page**,
not just hidden.

Headless was chosen over an offscreen headed window: no window
stealing focus and no display requirement, identical on Windows,
macOS and Linux. The trade-off is audio — headless Chrome has no
speaker output, so browser mode is eyes-only, like playlist mode.

Honest limitations:

- TikTok may show a **captcha/verification or login wall** to the
  embedded browser. Sakura detects what it can, tells you, and
  suggests `/tiktok login` to resolve it in the visible window. It
  does not try to bypass anti-bot checks.
- A Chrome instance runs in the background while the mode is on. It
  uses noticeably more CPU/RAM than the ffmpeg playlist player.
- If the browser fails to start (no Chrome installed, profile still
  open in the login window, Chrome exits), Sakura says why and falls
  back to the playlist folder when it has videos.
- The profile can only be open in one Chrome at a time: close the
  login window before turning the mode on.

## Playlist mode: where the videos come from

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

## Side video: Subway Surfers

`/tiktok subway` plays gameplay next to the main video, muted and in a
loop. The first time, it downloads a "No Copyright" clip from the official
Subway Surfers channel, with yt-dlp, into
`<config>/sakura/tiktok/subway/`. Any video in that folder works, and
while there is one it shows up whenever `/tiktok` is on. It needs ffmpeg,
even beside the browser feed, and hides when the terminal is too narrow
for two videos.

## Requirements and limitations

- **Chrome, Chromium, Brave or Edge** for browser mode (found on
  `PATH` or in the usual install locations; `AGENT_BROWSER_EXECUTABLE_PATH`
  overrides discovery).
- **ffmpeg** for playlist mode decoding: on `PATH`, or installed with
  `sakura ffmpeg download`. Browser mode does not need it.
- **yt-dlp** on `PATH` is only needed for URL downloads.
- **No audio** in either mode. Eyes only.
- Windows Terminal, kitty, WezTerm and Ghostty show the video in real
  pixels (Sixel or Kitty graphics). Everywhere else, and in tmux or
  Zellij, it is drawn with half-block truecolor characters (`▀`), which
  is much coarser. With `NO_COLOR`, frames render as luminance shades.
- Video runs at 12 fps, center-cropped to portrait 9:16. Browser mode
  shows only the video, cut out of the TikTok page.
- Pausing playlist mode kills the ffmpeg child and resumes with
  `-ss <offset>`. Exiting the mode or quitting Sakura kills every
  child (ffmpeg, yt-dlp, Chrome, login window) — nothing leaks.
