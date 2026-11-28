# Deployment HG680P (Armbian)

1. Buat user: `useradd -r -s /usr/sbin/nologin sukamoto`
2. Direktori:
   - `/opt/sukamoto` — binary + `.env` (mode 600)
   - `/var/lib/sukamoto` — `sukamoto.db`, `uploads/`, `backups/`
   - `/var/log/sukamoto`
3. Build di mesin ARM64 atau cross-compile dengan CGO toolchain ARM64:
   `./scripts/build-arm64.sh`
4. Salin binary ke `/opt/sukamoto/sukamoto`
5. Set env di `/opt/sukamoto/.env` dari `.env.example` (SESSION_SECRET panjang, ADMIN_EMAIL, ADMIN_PASSWORD)
6. Unit systemd: salin `scripts/sukamoto.service` ke `/etc/systemd/system/`
7. `systemctl daemon-reload && systemctl enable --now sukamoto`
8. Reverse proxy / tunnel HTTPS di depan port aplikasi
9. Jadwalkan `scripts/backup.sh` via cron; simpan salinan off-device

Build command (PRD):
`CGO_ENABLED=1 GOOS=linux GOARCH=arm64 go build -o sukamoto ./cmd/server`
