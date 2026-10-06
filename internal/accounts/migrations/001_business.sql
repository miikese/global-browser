CREATE TABLE IF NOT EXISTS schema_migrations (version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS users (
 id TEXT PRIMARY KEY, email TEXT NOT NULL UNIQUE, password_hash BLOB NOT NULL,
 role TEXT NOT NULL CHECK(role IN ('USER','ADMIN','SUPER_ADMIN')),
 status TEXT NOT NULL CHECK(status IN ('ENABLED','DISABLED','SUSPENDED')),
 auth_version INTEGER NOT NULL, protected_owner INTEGER NOT NULL DEFAULT 0,
 created_at TEXT NOT NULL, updated_at TEXT NOT NULL, last_login TEXT,
 total_sessions INTEGER NOT NULL DEFAULT 0, free_started_at TEXT, free_expires_at TEXT,
 complimentary INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS plans (
 id TEXT PRIMARY KEY, name TEXT NOT NULL, description TEXT NOT NULL,
 duration_days INTEGER NOT NULL CHECK(duration_days BETWEEN 1 AND 3650), billing_period TEXT NOT NULL,
 enabled INTEGER NOT NULL, ngn_price INTEGER NOT NULL CHECK(ngn_price >= 0),
 usd_price INTEGER NOT NULL CHECK(usd_price >= 0), daily_sessions INTEGER NOT NULL CHECK(daily_sessions BETWEEN 1 AND 100000),
 session_minutes INTEGER NOT NULL CHECK(session_minutes BETWEEN 1 AND 1440), concurrent_sessions INTEGER NOT NULL CHECK(concurrent_sessions BETWEEN 1 AND 32),
 created_at TEXT NOT NULL, updated_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS subscriptions (
 id TEXT PRIMARY KEY, user_id TEXT NOT NULL REFERENCES users(id), plan_id TEXT NOT NULL REFERENCES plans(id),
 status TEXT NOT NULL CHECK(status IN ('PENDING','ACTIVE','EXPIRED','CANCELLED','SUSPENDED')),
 started_at TEXT NOT NULL, expires_at TEXT NOT NULL, currency TEXT NOT NULL CHECK(currency IN ('NGN','USD')),
 amount_paid INTEGER NOT NULL CHECK(amount_paid >= 0), payment_id TEXT UNIQUE REFERENCES payments(id),
 reference TEXT NOT NULL, plan_snapshot TEXT NOT NULL, created_at TEXT NOT NULL, updated_at TEXT NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS one_active_subscription ON subscriptions(user_id) WHERE status='ACTIVE';
CREATE INDEX IF NOT EXISTS subscription_users ON subscriptions(user_id, created_at);
CREATE TABLE IF NOT EXISTS payments (
 id TEXT PRIMARY KEY, user_id TEXT NOT NULL REFERENCES users(id), plan_id TEXT NOT NULL REFERENCES plans(id),
 provider TEXT NOT NULL, provider_reference TEXT NOT NULL, amount INTEGER NOT NULL CHECK(amount >= 0),
 currency TEXT NOT NULL CHECK(currency IN ('NGN','USD')),
 status TEXT NOT NULL CHECK(status IN ('PENDING','SUCCESS','FAILED','CANCELLED','REFUNDED')),
 plan_snapshot TEXT NOT NULL, created_at TEXT NOT NULL, verified_at TEXT,
 UNIQUE(provider, provider_reference)
);
CREATE TABLE IF NOT EXISTS payment_events (
 provider TEXT NOT NULL, event_id TEXT NOT NULL, payment_id TEXT NOT NULL REFERENCES payments(id),
 created_at TEXT NOT NULL, PRIMARY KEY(provider,event_id)
);
CREATE TABLE IF NOT EXISTS notifications (
 id TEXT PRIMARY KEY, user_id TEXT NOT NULL REFERENCES users(id), type TEXT NOT NULL,
 channel TEXT NOT NULL CHECK(channel IN ('IN_APP','EMAIL_READY')),
 title TEXT NOT NULL, message TEXT NOT NULL, created_at TEXT NOT NULL, read_at TEXT,
 dedupe_key TEXT NOT NULL UNIQUE
);
CREATE INDEX IF NOT EXISTS notification_users ON notifications(user_id, created_at);
CREATE TABLE IF NOT EXISTS system_settings (id INTEGER PRIMARY KEY CHECK(id=1), value TEXT NOT NULL, updated_at TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS usage_records (
 id TEXT PRIMARY KEY, user_id TEXT NOT NULL REFERENCES users(id), session_id TEXT UNIQUE,
 status TEXT NOT NULL CHECK(status IN ('PENDING','ACTIVE','ENDED')),
 created_at TEXT NOT NULL, expires_at TEXT, ended_at TEXT
);
CREATE INDEX IF NOT EXISTS usage_users ON usage_records(user_id, created_at);
CREATE TABLE IF NOT EXISTS admin_audit_logs (
 id TEXT PRIMARY KEY, admin_user_id TEXT NOT NULL REFERENCES users(id), action TEXT NOT NULL,
 target TEXT NOT NULL, old_value TEXT NOT NULL, new_value TEXT NOT NULL, created_at TEXT NOT NULL
);
