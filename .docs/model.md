# Model từ gateway

## Tự động lấy danh sách

`wj configure`, `wj auth` và `-use-profile` luôn lấy danh sách mới từ gateway. Mỗi gateway
đặt tên một kiểu, nên tool giữ nguyên từng tên trong danh sách, không sửa và không đòi tên
có `claude` hay `gpt`. Tên trong các ví dụ ở đây chỉ để minh họa.

| App | Model Claude | Model khác |
|---|---|---|
| Claude Code | Tự cập nhật mỗi lần mở app | Cập nhật khi chạy các lệnh ở đây |
| Codex | Cập nhật khi chạy các lệnh ở đây | Cập nhật khi chạy các lệnh ở đây |

Gateway vừa thêm model thì chạy:

```text
wj fetch                       cập nhật model mới nhất từ gateway + gộp model tự thêm tay và áp dụng vào mọi tool
wj fetch add ID1,ID2           tự thêm model tay (khi gateway chưa liệt kê trong /v1/models nhưng đổi tên dùng được)
wj fetch remove ID1,ID2        xoá model đã thêm tay (bỏ tên để mở danh sách tick chọn)
wj fetch list                  xem model tự thêm tay đã lưu (không gọi mạng)
wj fetch -only claude,codex    chỉ áp dụng cho app chỉ định
wj fetch -dry-run              xem danh sách model và thay đổi dự kiến, không ghi file
wj models                      cùng cơ chế với wj fetch (bỏ qua cấu hình project)
```

Lệnh dùng key đã lưu trong từng app và không hỏi lại key.

**Tự thêm model tay (`wj fetch add`):** lưu theo từng gateway trong `~/.wj/custom-models.json` (không lưu key).
- Nếu tên bạn thêm **đã trùng** với danh sách `/v1/models` của gateway thì tự bỏ trùng, không lưu lặp.
- Nếu gateway **chưa liệt kê** thì lưu lại và gộp chung để áp dụng vào Claude Code (thêm thẳng vào `/model` kể cả tên có `claude`), Codex (`/model`), OpenCode và profile đã lưu.
- Khi sau này gateway chính thức thêm model đó vào `/v1/models`, lần chạy `wj fetch` tiếp theo tự bỏ khỏi danh sách tay để không bị trùng.

**Gateway có bản model mới** (vd thêm `cc/claude-opus-5-6` khi đang dùng `cc/claude-opus-5-5`, hoặc `cx/gpt-5.4` khi đang dùng `cx/gpt-5.3`):
- **Claude Code:** chuyển Opus, Sonnet, Haiku, Fable và model của subagent sang bản mới nhất của từng dòng (và bổ sung dòng còn thiếu hoặc model cũ đã bị gateway bỏ), sau khi thử thấy bản đó chạy qua Claude Code. Model mặc định đang là bản cũ thì cũng chuyển theo; model bạn tự chọn (vd một model GPT) giữ nguyên. Bản mới chưa chạy được thì giữ bản cũ.
- **Codex và OpenCode:** cập nhật đầy đủ danh sách model mới nhất, đồng thời nâng model mặc định lên bản mới nhất cùng dòng (hoặc chuyển sang model mới nhất nếu model cũ đã bị gateway xoá). Model bạn tự chọn từ dòng khác mà gateway vẫn còn thì giữ nguyên.
- **Profile đã lưu (`~/.wj/profiles/`):** tự đồng bộ danh sách model mới cho các profile dùng cùng gateway.

`wj fetch` và `wj models` chỉ cập nhật danh sách model và kết nối. Phần bạn tự thêm cho gateway đó (timeout, header, giới hạn từng model, `request_max_retries`...) được giữ nguyên. Trong OpenCode, nếu model mặc định thuộc provider khác thì cũng giữ nguyên. Lệnh kết nối lại (`wj configure`) vẫn ghi mới như trước.

Tool in từng thay đổi: `lên bản mới: cc/claude-opus-5-5 → cc/claude-opus-5-6`.

## Claude chạy được là ưu tiên

Khi ghi cấu hình Claude Code qua gateway (`wj configure claude`, `-use-profile`, `wj fetch`, `wj models`), tool
thử từng model bằng đúng kiểu request Claude Code gửi (`/v1/messages`, stream, có tool):

- Model Claude là phần cốt lõi, luôn được ghi. Model mặc định được thử trước; nếu gateway không
  trả lời thì tool đổi sang Sonnet/Opus/Haiku đầu tiên chạy được và báo rõ.
- Model khác hãng (GPT, DeepSeek, Grok...) chỉ được thêm vào `/model` khi đã thử chạy được. Model
  nào lỗi thì bị bỏ, kèm số lượng bỏ, để không làm Claude Code gặp lỗi khi bạn chọn nhầm.
- Không thử được model Claude nào (mất mạng, sai key): tool vẫn ghi cấu hình bạn đã chọn và in
  cảnh báo `CHƯA kiểm chứng`.
- `-dry-run` không gọi mạng nên không thử gì.

Mỗi lần thử tốn vài token. Bản thử chỉ gồm một câu ngắn có tool, không đảm bảo mọi tính năng.

## Gateway từ chối Claude Code (lỗi 400 `reasoning_effort`)

Có gateway trả `400 reasoning_effort: Extra inputs are not permitted` cho mọi model Claude khi
request mang danh tính Claude Code (`User-Agent: claude-cli/...`, `x-app: cli`), trong khi cùng
request từ client khác thì chạy. `wj models test` sẽ hiện `HTTP 400` ở cột Claude Code.

Việc cần làm là báo cho gateway sửa. Trong lúc chờ, có thể bật đường vòng:

```text
wj -use-profile adnx -neutral-headers          bật, lưu vào profile
wj -use-profile adnx -neutral-headers=false    tắt
```

Cờ này chỉ dùng được với kết nối Gateway và mặc định tắt. Khi bật, tool ghi
`ANTHROPIC_CUSTOM_HEADERS` vào cấu hình Claude: Claude Code gửi `User-Agent: wj-gateway-client/1`
và `x-app: wj` thay cho danh tính của nó, nên gateway không biết đó là Claude Code. Bộ thử model
cũng dùng header này, nên kết quả khớp với thực tế. Đường vòng này không sửa lỗi của gateway và
chỉ mới thử với một câu trả lời ngắn.

## Gateway làm hỏng tool search (cache read tăng vọt)

Có gateway đổi tên mọi tool trước khi gửi lên Anthropic (`Monitor` thành `Monitor_ide`) nhưng
quên đổi tên trong khối `tool_reference`. Khi Claude Code nạp một tool hoãn (ToolSearch),
Anthropic trả `400 Tool reference 'Monitor' not found in available tools`. Claude Code liền tắt
tool search và gửi đủ định nghĩa mọi tool ở mọi lượt sau. Với MCP lớn (kitwright, rea,
ldplayer) mỗi lượt thêm khoảng 280k token đọc cache.

Dấu hiệu trong file phiên: `[Tool references removed - tool search not enabled]`.

Gateway đã điều tra sửa lỗi này ngày 2026-11-11: `tool_reference` tên gốc chạy với mọi tool đã thử (43/43). Bằng chứng, lỗi phụ còn lại và script kiểm tra lại: [gateway.md](gateway.md) (script kiểm tra dùng được cho mọi gateway).

Với gateway khác còn lỗi này, cần báo gateway đổi tên cả `tool_reference.tool_name`. Trong lúc chờ, chạy Claude
qua proxy đo token (`wj proxy run claude` hoặc `wj proxy project on` + `wj proxy start`): khi
gateway trả lỗi trên lần đầu, proxy thêm `_ide` vào tên trong `tool_reference` gửi tới gateway
đó, nên lần thử lại của Claude Code chạy được và tool search giữ nguyên. Gateway không trả lỗi
này thì proxy không đụng gì.

Đổi hậu tố bằng `--set tool_ref_suffix=...` khi tự chạy mitmproxy; để rỗng là tắt. Proxy
chỉ sửa đúng tên trong `tool_reference`, không ghi nội dung request vào log.

## Dùng chéo model

Claude Code chỉ gửi `/v1/messages`, Codex chỉ gửi `/v1/responses`. Cả hai app đều chọn
được model khác hãng, nhưng gateway phải tự chuyển đổi đường gửi đó.

Hãng không hỗ trợ chính thức việc này, nên có thể lỗi ở tool, suy luận hoặc nén ngữ cảnh.
Thử thật trước khi dùng:

```text
wj models test                 thử mọi model, tốn vài token, có hỏi trước
wj models test -models a,b     chỉ thử vài model
```

```text
MODEL               /v1/messages (Claude Code)  /v1/responses (Codex)
cc/claude-opus-5-5  OK                          HTTP 404
cx/gpt-6.1-sol      HTTP 429                    OK
```

`OK` ở cột nào thì app đó chọn model này được. Lệnh chỉ thử một câu ngắn có tool, không
đảm bảo mọi tính năng của app.
