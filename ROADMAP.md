# GoIgniter hardening and feature checklist

Kerjakan berurutan; item selesai sudah diuji pada project saat ini.

## Tahap 1 — Fondasi keamanan dan database

- [x] Pool database bersama dengan batas koneksi configurable.
- [x] Server-side session dengan expiry, cookie flags, dan rotasi ID.
- [x] CSRF token terikat ke session untuk request yang mengubah state.
- [x] Rate limit untuk endpoint login dan registrasi.
- [x] Security headers diterapkan pada route dan file statis.
- [x] Migration dan rollback transactional pada database yang mendukungnya.
- [x] Query Builder memvalidasi nama tabel/kolom dan bind nilai sebagai parameter.
- [x] Test session, CSRF, rate limit, security headers, dan identifier SQL.

## Tahap 2 — Keamanan aplikasi

- [x] Session store interface dengan backend Memory dan Redis opsional.
- [x] Cooldown percobaan login, password minimum/maximum, serta error autentikasi generik.
- [x] Upload helper dengan batas ukuran, MIME allowlist, nama acak, dan larangan menyimpan di `public/`.
- [x] CORS origin allowlist serta trusted-proxy CIDR; forwarded IP diabaikan jika peer tidak dipercaya.
- [x] Rule validator reusable dan diterapkan pada registrasi.
- [x] Redis integration test (jalankan dengan `GOIGNITER_REDIS_TEST_ADDR` pada environment yang menyediakan Redis).
- [x] Account cooldown/rate limiter shared lintas instance melalui Redis opsional; Memory tetap default.
- [x] Integrasikan upload helper ke form avatar profil: JPEG/PNG, batas 5 MiB, storage privat, dan route gambar terautentikasi.

## Tahap 3 — Performa dan operasi

- [x] Cache template hasil parse di production, dengan reload hanya pada development.
- [x] Cache interface dengan TTL dan backend memory/Redis.
- [x] Logger terstruktur, request ID, status code, latency, dan graceful shutdown.
- [x] Health/readiness endpoint serta metrics opsional.
- [x] Benchmark router, template, dan database pool sebelum optimasi lebih lanjut.

## Tahap 4 — Kemampuan framework

- [x] PATCH/HEAD/OPTIONS, named routes, URL generation, dan respons 405.
- [x] Database transaction API, joins, pagination, dan dialect-aware query builder.
- [x] Model CRUD terhubung penuh ke Entity, termasuk update berbasis changed fields.
- [x] Layout/partial template dan file upload/storage abstraction.
- [x] HTTP test helpers, integration test berbasis database (opt-in), dan dokumentasi API.

## Tahap 5 — Shield authentication

- [x] Session/password auth memakai akun lama dan tetap mempertahankan hash password.
- [x] Groups, direct/group permissions, listing, grant/revoke, dan route filters.
- [x] Email verification dan password reset memakai SMTP, dengan token single-use tersimpan sebagai hash.
- [x] Personal access token dengan scopes, expiry, revocation, dan last-used tracking.
- [x] TOTP MFA dengan secret terenkripsi, one-time recovery codes, dan replay protection.
- [x] OIDC login Google dan provider OIDC generik dengan state, nonce, dan PKCE.
- [x] Config, halaman login/register/reset, dokumentasi route, dan tes fokus.

Jalankan `go run main.go migrate` secara eksplisit sebelum menggunakan Shield.
Seluruh skema Auth/Shield dikonsolidasikan dalam satu migrasi,
`migrations/002_create_auth_tables.sql`; migrasi belum dijalankan terhadap
database aktif. Kompatibilitas migrasi `001_create_users.sql` dan
`002_create_auth_tables.sql` dengan PostgreSQL belum diverifikasi.
