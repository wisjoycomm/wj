# Sửa lỗi: giữ cấu hình của bạn, đếm token proxy đúng hơn

What changed:
- `wj fetch` và `wj models` giữ phần bạn tự thêm cho provider trong OpenCode và Codex, và giữ model mặc định OpenCode nếu nó thuộc provider khác.
- `wj proxy project on` không ghi đè `NODE_EXTRA_CA_CERTS` hay `NO_PROXY` bạn tự đặt (trước đây chỉ kiểm tra `HTTPS_PROXY`).
- `wj proxy stop` chỉ tắt đúng tiến trình proxy, không tắt chương trình khác đang mang số pid cũ.
- `wj proxy usage` không còn đếm token cache hai lần cho Codex và các API kiểu OpenAI. Dòng đã ghi trong log trước đây giữ số cũ.
- `wj check` đọc đúng thư mục theo `CLAUDE_CONFIG_DIR` và `XDG_CONFIG_HOME`, và đọc được JSONC có chú thích sau dấu phẩy cuối.
- Tối ưu mạng: bỏ tick gói mặc định thì không đổi gì (trước đây gói mặc định vẫn chạy).
- `wj usage prune -older` từ chối số ngày quá lớn (trước đây số này bị tràn và `-yes` có thể xoá mọi file phiên).
- Bỏ vào thùng rác báo lỗi thay vì treo khi tên file quá dài.
- `wj proxy run -proxy http://user:pass@...` giữ tên đăng nhập của bạn (số liệu khi đó không tách theo project) và không in mật khẩu ra màn hình.
- `wj tools ... -shell` chỉ lưu shell mặc định sau khi bạn xác nhận.
- `wj-setup usage` chạy nhanh hơn: bỏ qua file phiên cũ hơn khoảng đang xem.

Why: đây là các lỗi tìm được khi rà soát code; một số làm mất cấu hình hoặc dữ liệu của bạn.

How to change it back: cài lại bản wj trước đó, hoặc revert commit này.
