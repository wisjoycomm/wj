package main

import (
	"fmt"
	"io"
	"strings"
)

const helpMain = `wj - cài và kết nối công cụ lập trình AI cho máy mới

CÁCH DÙNG NHANH
  wj                 mở menu, chọn bằng số (dễ nhất)
  wj help CHỦ_ĐỀ     xem hướng dẫn chi tiết một chủ đề

CHỦ ĐỀ HƯỚNG DẪN
  help claude    kết nối Claude Code (gateway, token OAuth, API key, đăng nhập web)
  help codex     kết nối Codex CLI / OpenCode
  help usage     xem token mọi project: wj usage, wj overlay
  help fetch     cập nhật model mới nhất từ gateway và áp dụng vào tool (wj fetch / wj models)
  help proxy     đo token bằng mitmproxy (cho app khác Claude/Codex)
  help apps      cài / cập nhật ứng dụng
  help tools     bộ công cụ dòng lệnh, quản lý cửa sổ
  help net       chẩn đoán & tối ưu độ ổn định mạng Windows (DNS, Wi-Fi, jitter, khôi phục)
  help init      setup ban đầu cho một project (rule chung, rule theo job, skill Orca)
  help check     xem các agent có khớp cấu hình không
  help doctor | plan | verify | digest | map | guard | trash    từng lệnh của project
  help words    giải thích các từ hay gặp (gateway, token, profile...)

CÀI MÁY VÀ KẾT NỐI
  wj apps list                   xem app nào đã cài
  wj apps install claude,codex   cài app còn thiếu
  wj net diagnose                chẩn đoán mạng Windows (chỉ đọc: DNS, ping/jitter, Wi-Fi)
  wj net optimize                tối ưu độ ổn định mạng Windows (tự sao lưu, khôi phục bằng wj net revert)
  wj configure claude            kết nối Claude Code
  wj configure codex             kết nối Codex
  wj -use-profile adnx -run      đổi sang kết nối "adnx" và mở Claude
  wj fetch                       cập nhật model mới nhất từ gateway và áp dụng vào mọi tool
  wj models                      lấy lại danh sách model từ gateway (cùng cơ chế với wj fetch)
  wj check                       so cấu hình giữa các agent (chỉ đọc)

XEM TOKEN
  wj usage                       token Claude, Codex, OpenCode, Antigravity theo ngày/tuần/tháng, tự cập nhật
  wj overlay                     token luôn nổi trên màn hình, cùng kỳ với wj usage (Windows)
  wj proxy run claude            mở Claude qua mitmproxy (tự cài, tự bật)
  wj direct                      Claude gọi thẳng gateway, bỏ proxy đo token

PROJECT: TIẾT KIỆM TOKEN
  wj init                        cài kit cho project đang đứng (-lite: phần không cần wj)
  wj doctor                      kiểm tra máy và project, báo vấn đề, sửa (-dry-run chỉ báo, -ai nhờ AI gợi ý)
  wj digest                      lỗi lặp lại (Claude, Codex, Antigravity), chỗ lãng phí token, memory của project (cho /orca-dream)
  wj map                         ghi .claude/map.md: mỗi thư mục một dòng, script, asset theo loại, file chính
  wj plan                        PLAN.md một bảng: task sẵn sàng, check format, worker cho model khác
  wj trash <file>...             chuyển file vào thùng rác thay vì xoá hẳn

AGENT TỰ GỌI (bạn ít khi gõ)
  wj verify T-01                 worker: kiểm tra một task trong worktree
  wj guard                       hook cho Claude Code & Antigravity: chặn lượt đọc tốn token (wj init tự gắn)

TOOL NÀY
  wj update                      cập nhật chính tool này
  wj version                     xem phiên bản

Thêm -dry-run vào hầu hết lệnh để xem trước, không thay đổi gì.`

const helpClaude = `KẾT NỐI CLAUDE CODE

  wj configure claude    (hoặc: wj auth) - hỏi từng bước

Bạn đang có gì?                                    Chọn
  Domain công ty (vd ai.adnx.vn) + key của domain   1. Gateway
  Token bắt đầu bằng sk-ant-oat...                  2. Token OAuth
  API key từ console.anthropic.com (sk-ant-api...)  3. API key
  Tài khoản Claude Pro/Max, đăng nhập trên web      4. Đăng nhập web

Lệnh có sẵn tham số (không phải trả lời câu hỏi):
  Gateway:   wj auth -auth gateway -only claude -base-url ai.adnx.vn -profile adnx
  OAuth:     wj auth -auth oauth -profile work
  API key:   wj auth -auth api-key -profile api
  Web:       wj auth -auth login

Lưu & đổi kết nối (profile):
  -profile TÊN          lưu kết nối vừa nhập với tên này
  -list-profiles        xem các kết nối đã lưu (không hiện key)
  -use-profile TÊN      chuyển sang kết nối đã lưu
  -run                  mở Claude ngay sau khi xong

Áp dụng cho đâu (hỏi khi chạy trong một project git):
  -scope global         toàn máy, ghi ~/.claude/settings.json (mặc định)
  -scope project        chỉ project đang đứng, ghi <project>/.claude/settings.local.json
                        (git bỏ qua). Kết nối toàn máy bị che trong project đó.
  -dir THƯ_MỤC          với -scope project: project khác thư mục đang đứng
  Codex, Cursor, Antigravity chỉ có toàn máy.

Tham số khác:
  -install-claude       tự cài Claude Code nếu máy chưa có
  -auth-header x-api-key  khi gateway đòi header x-api-key thay vì Bearer
  -skip-check -models ID1,ID2   gateway không có /v1/models: tự nhập tên model
  -key-stdin            đọc key từ stdin (cho script), không hiện ra màn hình
  -no-login             (đăng nhập web) chỉ dọn cấu hình, chưa mở trình duyệt
  -neutral-headers      (gateway) Claude Code gửi header trung tính thay vì danh tính Claude Code.
                        Chỉ dùng khi gateway từ chối Claude Code (lỗi 400 reasoning_effort).
                        Được lưu trong profile; tắt bằng -neutral-headers=false
  -dry-run              xem trước, không ghi file, không gọi mạng

Model qua gateway: tool lấy danh sách model của gateway, gán Opus/Sonnet/Haiku/Fable
bản mới nhất, bật CLAUDE_CODE_ENABLE_GATEWAY_MODEL_DISCOVERY để Claude tự cập nhật
model Claude, và thêm model khác (GPT...) vào /model. Mỗi lần -use-profile, danh sách
được lấy lại và lưu vào profile. Xem thêm: wj help models.

Sau khi đổi: mở phiên Claude MỚI và gõ /status để kiểm tra.
Tool giữ nguyên hooks, plugin, statusLine; file cũ được sao lưu .bak-<thời gian>.

Lỗi hay gặp: dán token sk-ant-oat vào mục Gateway -> báo 401. Token OAuth phải
chọn mục 2. Cookie sessionKey (sk-ant-sid...) của trình duyệt KHÔNG dùng được.`

const helpCodex = `KẾT NỐI CODEX CLI / OPENCODE

  wj configure codex      hỏi từng bước
  wj configure opencode

Codex có 3 cách:
  1. Đăng nhập ChatGPT     wj configure codex -auth login
                           (máy không mở được trình duyệt: thêm -device-auth)
  2. API key OpenAI        wj configure codex -auth api-key
  3. Gateway công ty       wj configure codex -auth gateway -base-url ai.adnx.vn
     Dùng lại gateway đã lưu cho Claude (khỏi nhập key lần nữa):
                           wj configure codex -from-profile adnx

  Gateway cho Codex phải hỗ trợ /v1/responses. Tool lấy TẤT CẢ model của gateway
  đưa vào /model của Codex (GPT mới nhất đứng đầu, làm mặc định). Chạy lại lệnh
  bất cứ lúc nào để cập nhật khi gateway thêm model.
  Chỉ muốn một model: -models cx/gpt-6.1-sol
  Gateway không có /v1/models: thêm -skip-check -models TÊN_MODEL

  Cấu hình ghi vào ~/.codex/config.toml và ~/.codex/wj-models.json
  (giữ projects, MCP, hooks; có sao lưu).
  Token Claude (sk-ant-...) KHÔNG dùng cho Codex.

OpenCode:
  -auth login                          đăng nhập trong OpenCode
  -auth api-key -provider-id openai    key OpenAI trực tiếp
  -auth api-key -provider-id anthropic key Anthropic trực tiếp
  -auth gateway -base-url DOMAIN       gateway công ty (lấy đủ model của gateway)
  -from-profile adnx                   dùng lại gateway đã lưu cho Claude
  -scope project [-dir THƯ_MỤC]        chỉ project này: ghi opencode.json trong project
                                       (git bỏ qua); mặc định -scope global = toàn máy
  Codex chỉ kết nối toàn máy (Codex bỏ qua provider trong config của project).

Cursor, Antigravity, Orca tự đăng nhập trong app; configure chỉ in hướng dẫn.`

const helpApps = `CÀI / CẬP NHẬT ỨNG DỤNG

  wj apps list                     app nào đã cài, app nào thiếu (không cần mạng)
  wj apps install                  mở danh sách tick chọn riêng từng app, ấn Enter cài 1 thể
  wj apps install claude,codex     cài thẳng app còn thiếu (bỏ qua app đã có)
  wj apps install all -dry-run     xem sẽ cài gì
  wj apps update                   mở danh sách tick chọn riêng từng app để cập nhật
  wj apps update codex,orca        cập nhật (chỉ khi bạn gọi lệnh này)

Tên app: claude, codex, opencode, cursor-agent, cursor, antigravity (agy),
         antigravity-ide, orca, mitmproxy

Windows cần WinGet cho opencode/cursor/antigravity-ide/mitmproxy; macOS cần Homebrew.
Cài xong mà gõ lệnh không thấy: đóng terminal, mở cái mới.`

const helpTools = `BỘ CÔNG CỤ DÒNG LỆNH & QUẢN LÝ CỬA SỔ

  wj tools list                              xem danh sách từng công cụ và ID
  wj tools install cli                       mở danh sách tick chọn riêng từng công cụ + cấu hình shell
  wj tools install cli -items wt,rg,git      cài thẳng các công cụ chỉ định (thêm shell-config nếu chỉ cập nhật profile)
  wj tools install cli -groups 1,2,4         chọn nhanh theo nhóm cũ
  wj tools shell [powershell|cmd]            chọn shell mặc định trên Windows (áp dụng Windows Terminal & Komorebi)
  wj tools install wm [-shell cmd]           quản lý cửa sổ kiểu i3 (Alt+Enter mở shell mặc định, Alt+Shift+Enter mở Admin)
  wj tools install wsl                       WSL2 + Ubuntu, giới hạn RAM (Windows)
  wj tools uninstall cli | wm                gỡ (cli mở danh sách tick chọn từng công cụ)

Windows dùng Windows PowerShell 5.1 có sẵn (không cần PowerShell 7) hoặc CMD + Clink:
tự cấu hình UTF-8, PSReadLine >= 2.2 (gợi ý lệnh mờ), PSFzf (Ctrl+R/Ctrl+T), Starship, zoxide.`

const helpCheck = `XEM CÁC AGENT CÓ KHỚP CẤU HÌNH KHÔNG

  wj check    chỉ đọc, không ghi gì, không cần mạng

Với Claude, Codex, Antigravity, Cursor, OpenCode, lệnh cho biết: đã cài chưa, đang
kết nối kiểu gì, có file chỉ dẫn chung chưa, có MCP server và skill nào. Sau đó liệt
kê thứ mà agent này có còn agent khác đã cài thì thiếu.

Chỉ hiện tên, không bao giờ hiện key: giá trị trong file cấu hình không được in ra.`

const helpUsage = `XEM TOKEN MỌI PROJECT

Đọc thẳng file phiên của Claude Code, Codex, OpenCode và Antigravity trên máy này. Không cần proxy và không
ghi gì vào file phiên. Mạng chỉ dùng để lấy bảng giá model mới của OpenRouter, mỗi ngày một lần, lưu ở
~/.wj/prices.json (tắt: WJ_PRICES_UPDATE=off); tính cả phiên mở từ Orca. Các worktree của một repo gộp về
một project.

  wj overlay              cửa sổ nhỏ luôn nổi: mọi project đang mở/đang chạy và tổng cả máy;
                          project mới tự hiện; bấm đúp để xem chi tiết, kéo để đổi chỗ,
                          chuột phải mở menu: kỳ (hôm nay, tuần này, tháng này, như wj usage),
                          độ trong suốt, cỡ chữ, đóng.
                          Cài đặt được nhớ trong overlay.json
  wj overlay -period week   mở với kỳ tuần này (today, week, month; mặc định today)
  wj overlay -opacity 35    độ đục nền 20-100% (mặc định 50), đổi ngay nếu overlay đang mở, được nhớ
  wj overlay -limit-5h 20M -limit-week 500M
                          hạn mức token: đã dùng/hạn mức và % của block 5 giờ và của 7 ngày, vàng từ 80%,
                          đỏ khi vượt; mặc định max = kỷ lục của bạn; off để ẩn; được nhớ
  wj overlay -warn 5M     dòng tổng hiện 16.5M/5M, chuyển vàng từ 80% ngưỡng, đỏ khi vượt,
                          có thanh màu dưới dòng tổng
  wj overlay stop         đóng overlay (overlay hiện chỉ có trên Windows)
  wj usage                màn hình tương tác: báo cáo ở trên, danh sách lệnh (dropdown) và dòng nhập ở dưới.
                          Kỳ: day, week, month (1 2 3); ← → kỳ trước/sau; ↑↓ cuộn. Tab vào danh sách lệnh,
                          ở đó ↑↓ chọn → báo cáo đổi theo ngay; Enter chốt; gõ để lọc; Esc rời; q hoặc Ctrl+C
                          thoát. Lần đầu mở có dòng % đọc phiên. Lệnh: day, week, month, analytics, agents, open, blocks, limit, top, project, app, reset, help.
                          Đầu báo cáo có bảng ngày/tuần/tháng và biểu đồ token theo kỳ; cuối có cây tổng hợp.
                          Phiên Claude đang mở có dấu ● (đang trả lời) hoặc ○ (rảnh); gõ open để chỉ xem chúng
  wj usage week           không có terminal (pipe, script) hoặc có kỳ/cờ: in một lần rồi thoát
                          kỳ: today, yesterday, week, lastweek, month, lastmonth, 7d (N ngày gần nhất),
                          2026-11-09, 2026-W45, 2026-11, 2026-11-01..2026-11-09. Tuần bắt đầu thứ Hai
  wj usage month -top 0   -top N số session hiện ra (mặc định tự vừa màn hình / 20, 0 = tất cả)
  wj usage today -agents  liệt kê từng worker (subagent) dưới session của nó: mô tả việc, model, lượt, token, ≈USD
  wj usage lastweek -project game -app claude    lọc theo project, app (claude, codex, opencode, antigravity)
  wj usage blocks         khối 5 giờ như gói Claude tính: mỗi khối lượt, token, ≈USD; khối đang chạy có tốc độ
                          (token/phút, ≈USD/giờ) và dự kiến lúc hết khối. Cũng nhận kỳ: wj usage blocks week
  wj usage blocks -limit 5M   giới hạn token một khối: cột % và cảnh báo từ 80%; -limit max = khối lớn nhất trước đó
  wj usage analytics week phân tích vì sao tốn token: loại token (đọc/ghi cache, ra, suy nghĩ), cỡ ngữ cảnh,
                          tool mỗi lượt gọi, cache hết hạn, nén ngữ cảnh, phiên chính/worker, model, giờ trong ngày,
                          session tốn nhất và vài câu "Vì sao tốn". Kỳ như trên; không ghi kỳ = hôm nay
  wj usage prune          liệt kê file phiên Claude Code, Codex cũ hơn 30 ngày đã lưu đủ trong store (không xoá);
                          -older 90d đổi mốc, -yes xoá thật. Bỏ qua phiên đang mở. Phiên đã xoá không resume được nữa
  wj usage week -json     in JSON thay vì bảng (cho script, status line); cũng dùng với blocks, analytics và -since/-by
  wj usage -since 24h     bảng cũ theo project + app, có cột quy đổi USD theo giá API
  wj usage -by project-model   từng model trong mỗi project
  wj usage -by app        theo app + model; còn có -by project, -by model
  wj usage -project game -app codex
  -since 168h             khoảng thời gian (mặc định 24h); wj usage còn có -all

Thư mục: CLAUDE_CONFIG_DIR (nhiều thư mục cách nhau dấu phẩy; mặc định ~/.claude và ~/.config/claude),
CODEX_HOME, OPENCODE_DATA_DIR, ANTIGRAVITY_DATA_DIR (mặc định ~/.gemini/antigravity*).
Chỉ tính được khi file phiên còn trên máy. Chưa có: Cursor (token nằm trên máy chủ của họ). App khác: wj help proxy.`

const helpModels = `MODEL TỪ GATEWAY

  wj fetch                       lấy danh sách model mới nhất từ gateway + gộp model tự
                                 thêm tay (trùng với gateway sẽ tự bỏ) và áp dụng vào mọi tool
  wj fetch add ID1,ID2           tự thêm model tay (khi gateway không liệt kê nhưng đổi tên
                                 được); trùng với gateway sẽ tự bỏ, chưa có sẽ lưu và áp dụng ngay
  wj fetch remove ID1,ID2        xoá model đã thêm tay và áp dụng lại (bỏ ID để chọn bằng tick)
  wj fetch list                  xem các model tự thêm tay đã lưu (không gọi mạng)
  wj fetch -only claude,codex    chỉ áp dụng cho app chỉ định (dùng kèm add/remove được)
  wj fetch -dry-run              xem danh sách model và thay đổi dự kiến, không ghi file
  wj models                      lấy lại danh sách và cập nhật mọi app toàn máy
  wj models test                 gửi một câu ngắn có tool tới từng model, báo app nào dùng được
                                 (tốn vài token, hỏi trước; thêm -models ID1,ID2 để thử vài model)

Tên model giữ nguyên theo danh sách gateway trả về; mỗi gateway đặt tên một kiểu.
Model tự thêm tay được lưu theo từng gateway ở ~/.wj/custom-models.json (không lưu key):
khi gateway chính thức thêm model đó vào /v1/models, lần chạy wj fetch sau sẽ tự dọn bản trùng.

Tự động: wj configure, wj auth và -use-profile luôn lấy danh sách mới. Model Claude
trong Claude Code còn tự cập nhật mỗi lần mở app. Khi gateway thêm model mới, chạy
wj fetch để cập nhật danh sách và nâng các dòng model sang bản mới nhất cho mọi tool.

Dùng chéo model:
  Claude Code chỉ nói /v1/messages, Codex chỉ nói /v1/responses. App chọn được model
  khác hãng, nhưng gateway phải tự chuyển đổi đường đó. Hãng không hỗ trợ chính thức
  việc này: có thể lỗi ở tool, suy luận hoặc nén ngữ cảnh. Kiểm tra bằng wj models test.`

const helpInit = `SETUP BAN ĐẦU CHO MỘT PROJECT

  cd vào project, rồi:
  wj init                     hỏi loại job (tự phát hiện sẵn), cài rule + skill Orca
  wj init -type unity         chọn sẵn; nhiều loại thì: -type unity,web
  wj init -dry-run            xem trước, không ghi gì
  wj init -update             project đã có kit: không hỏi gì, giữ job và mức cũ, lấy bản kit mới, bỏ file kit cũ
  wj init -no-merge           không nhờ Claude Code gộp file đã có, không chuyển scripts/ docs/ cũ
  wj init -lite               chỉ phần không cần wj: rule, quyền, file cấm đọc (không skill Orca, không hook).
                              Người không cài wj lấy đúng phần này từ wj-kit-lite-<job>.zip trong release
  wj init -remove             gỡ kit: khối wj trong AGENTS.md, file giống bản kit, hook wj guard, quyền Orca.
                              File bạn đã sửa và phần bạn tự viết giữ nguyên; file gỡ vào thùng rác.
                              Thêm -dry-run để chỉ xem danh sách

Loại job: unity, web, go, python, dotnet. Luôn có rule chung cho mọi agent.

Tool cài (cho Claude Code và Antigravity):
  AGENTS.md              rule chung + rule theo job
  CLAUDE.md, GEMINI.md   ghi chú riêng cho Claude Code và Antigravity
  PLAN.md                kế hoạch task (một bảng)
  .claude/               skill /orca-orchestrator và /orca-dream, subagent orca-worker,
                         quyền chạy lệnh, file cấm đọc (lockfile, cache, .env),
                         hook wj guard chặn đọc cả file dài, và giới hạn output Bash
  .agents/               skills/ (orca-orchestrator, orca-dream wrapper và review-branch cho Antigravity và Codex),
                         skills.json (trỏ sang .claude/skills, loại trừ orca-orchestrator và orca-dream), hooks.json (hook wj guard cho Antigravity)
  .claude/settings.local.json   memory của Claude Code nằm trong project (.claude/memory/, vào git), tắt bớt skill (skillOverrides),
                         không còn ở ~/.claude. File này không vào git: mỗi worktree chạy wj init một lần
  .gitignore             .tmp/, worktree của worker, thư mục build của job

wj không bắt buộc: thiếu wj thì skill và worker làm tay các bước wj plan, wj verify (tốn token
hơn) và hook wj guard tự bỏ qua. /orca-dream cần bạn đưa output của wj digest.
Cách dùng: chạy /orca-orchestrator <mục tiêu> ở đâu (Claude Code, Antigravity hay Codex) thì agent đó làm
orchestrator; có Orca thì chạy worker qua Orca, không có Orca thì tự gọi nhau trực tiếp (subagent, claude -p, codex exec, agy -p), và /review-branch để duyệt chéo diff. Chi tiết: .docs/project.md.

An toàn khi chạy lại:
  - File đã có mà khác bản kit không bị ghi đè: Claude Code (claude -p) gộp bản kit vào, giữ mọi dòng
    của bạn, bản cũ sao lưu .bak-<giờ>. Không có claude, hoặc -no-merge: giữ nguyên.
  - Project từ kit trước 0.2.13 còn scripts/ hoặc docs/: Claude Code chuyển sang .tools/ và .docs/, sửa
    chỗ trỏ tới, không commit; file build/CI dùng thì để nguyên.
  - AGENTS.md: chỉ cập nhật phần nằm giữa dấu wj:begin / wj:end, phần bạn tự viết giữ nguyên.
  - settings.json và .gitignore: chỉ thêm, không xóa; lệnh bạn đã chặn vẫn bị chặn.

Xong thì commit các file này: worker Orca chỉ thấy file đã commit.`

const helpWords = `GIẢI THÍCH TỪ NGỮ

  Gateway / custom domain  Máy chủ trung gian của công ty (vd ai.adnx.vn) cấp key riêng
                           và chuyển tiếp tới nhiều model (Claude, GPT, DeepSeek...).
  Token OAuth (sk-ant-oat) Token dài hạn của tài khoản Claude Pro/Max, thường do
                           admin cấp hoặc tạo bằng "claude setup-token".
  API key                  Key trả tiền theo lượng dùng, từ console.anthropic.com
                           hoặc platform.openai.com.
  Profile                  Một kết nối Claude đã lưu có tên (vd adnx, work) để đổi nhanh.
  Model ID                 Tên model gateway dùng, vd cc/claude-opus-5-5, cx/gpt-6.1-sol.
  Proxy / mitmproxy        Chương trình đứng giữa app và gateway để đếm token đã dùng.
  Dry run (-dry-run)       Chạy thử: chỉ in ra sẽ làm gì, không thay đổi máy.`

func printHelp(args []string, input io.Reader, out io.Writer) error {
	topic := ""
	if len(args) > 0 {
		topic = strings.ToLower(args[0])
	}
	switch topic {
	case "":
		fmt.Fprintln(out, helpMain)
	case "claude", "auth":
		fmt.Fprintln(out, helpClaude)
	case "codex", "opencode", "configure":
		fmt.Fprintln(out, helpCodex)
	case "proxy", "mitmproxy":
		fmt.Fprintln(out, proxyHelp)
	case "apps", "app":
		fmt.Fprintln(out, helpApps)
	case "tools", "tool":
		fmt.Fprintln(out, helpTools)
	case "net", "network":
		_, err := io.WriteString(out, netHelp+"\n")
		return err
	case "usage", "top", "overlay":
		_, err := fmt.Fprintln(out, helpUsage)
		return err
	case "fetch", "models", "model":
		_, err := fmt.Fprintln(out, helpModels)
		return err
	case "init":
		fmt.Fprintln(out, helpInit)
	case "check":
		fmt.Fprintln(out, helpCheck)
	case "doctor":
		fmt.Fprintln(out, doctorHelp)
	case "plan":
		fmt.Fprintln(out, planHelp)
	case "verify":
		fmt.Fprintln(out, verifyHelp)
	case "trash":
		fmt.Fprintln(out, trashHelp)
	case "guard":
		fmt.Fprintln(out, guardHelp)
	case "digest", "dream", "map":
		fmt.Fprintln(out, digestHelp)
	case "words", "terms", "tu":
		fmt.Fprintln(out, helpWords)
	case "flags", "all":
		fmt.Fprintln(out, "Tất cả tham số kết nối Claude:")
		return runCLI([]string{"-help"}, input, out)
	default:
		return fmt.Errorf("không có chủ đề %q; gõ wj help để xem danh sách", topic)
	}
	return nil
}
