# Mobile-First Hybrid AI Coding & PR Pipeline — Feature List

## 1. Voice-to-Code & Task Kickoff
- **Voice-to-Spec Capture:** Speak rough ideas, bug reports, or feature requests; auto-transcribe with code-aware speech models (e.g., Whisper/Parakeet) that recognize repo symbols and file names.
- **Structured Plan Approval:** AI reads repo context and generates a short, tappable implementation plan before writing any code.
- **Model & Agent Agnostic ("Switzerland" Layer):** Plug into Claude Code, OpenAI Codex, Gemini CLI, or local LLMs without vendor lock-in.
- **Multi-Host Git Support:** Native integration with GitHub, GitLab, and Bitbucket APIs.

## 2. Hybrid Execution Engine (Local + Cloud)
- **Unified Runner Daemon:** Lightweight CLI daemon installed on a local machine (Mac/Linux/Windows) or inside a cloud container using the exact same API.
- **Zero-Config Local Networking:** Encrypted peer-to-peer connection to your local machine via Tailscale (no port forwarding or exposed IPs).
- **Automatic Local-to-Cloud Fallback:** Runs locally when your machine is awake; seamlessly spins up an ephemeral cloud sandbox if your laptop lid is closed or offline.
- **Offline Command Queueing:** Record voice instructions on a flight or subway; auto-dispatch as soon as connectivity returns.
- **Live Streaming Logs:** Real-time WebSocket stream of agent progress, terminal output, and test runs.

## 3. Mobile-Native PR Review & Iteration
- **Semantic Change Cards:** Swipeable, logic-grouped summaries of changes instead of raw side-by-side diffs.
- **Risk & Impact Radar:** Auto-flags high-risk edits (auth, database migrations, billing, `.env` changes, dependency bumps).
- **Tap-to-Explain Hunks:** Tap any code block to get a 2-sentence plain-English explanation of why it changed.
- **Voice Revision Loop:** Hold a button on any PR to request tweaks (e.g., *"Add a retry limit of 3 and write a unit test"*)—the agent commits directly to the same branch.
- **One-Tap Live Previews:** Open local dev servers (`localhost:3000` over Tailscale) or cloud preview URLs directly inside an in-app browser to verify UI changes.

## 4. Security, Guardrails & Approval
- **Gated Biometric Merge:** Require Face ID / Touch ID + green CI checks before merging to protected branches.
- **Command Allowlisting & Sandboxing:** Block destructive shell commands (e.g., `rm -rf`, `git push --force`) unless explicitly approved with a confirmation prompt.
- **End-to-End Encrypted Relay:** Zero-knowledge encryption for any traffic routed through cloud relays; code stays on user hardware in Local Mode.
- **Audit Trail:** Full log of every voice prompt, agent action, terminal command, and approval.

## 5. Additional High-Value Ideas (Differentiators)
- **Audio PR Briefings ("Commute Mode"):** Text-to-speech walkthrough of open PRs so you can review code hands-free while walking or driving, then reply by voice.
- **Smart Push Notifications:** Actionable notifications only when an agent finishes, hits a blocker, or needs permission to run a sensitive command.
- **Multi-Branch Parallel Orchestration:** Spin up 3 agents on 3 different issues simultaneously and switch between them like chat threads.
- **Instant Rollback Button:** One-tap `git revert` if a mobile-approved merge breaks production or fails post-merge health checks.
- **Team Handoff Mode:** Flag a PR as "Needs Laptop Review" with a voice note attached so you (or a teammate) can pick it up on desktop later.
