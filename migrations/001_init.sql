CREATE EXTENSION IF NOT EXISTS pgcrypto;

CREATE TABLE IF NOT EXISTS users (
 id BIGSERIAL PRIMARY KEY,
 email TEXT NOT NULL UNIQUE,
 username TEXT NOT NULL UNIQUE,
 password_hash TEXT NOT NULL,
 created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS accounts (
 id BIGSERIAL PRIMARY KEY,
 user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 number TEXT NOT NULL UNIQUE,
 balance NUMERIC(18,2) NOT NULL DEFAULT 0 CHECK (balance >= 0),
 currency CHAR(3) NOT NULL DEFAULT 'RUB' CHECK (currency='RUB'),
 created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS cards (
 id BIGSERIAL PRIMARY KEY,
 user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 account_id BIGINT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
 number_encrypted BYTEA NOT NULL,
 expiry_encrypted BYTEA NOT NULL,
 cvv_hash TEXT NOT NULL,
 data_hmac TEXT NOT NULL,
 created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS transactions (
 id BIGSERIAL PRIMARY KEY,
 user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 from_account_id BIGINT REFERENCES accounts(id),
 to_account_id BIGINT REFERENCES accounts(id),
 type TEXT NOT NULL CHECK (type IN ('deposit','withdrawal','transfer','card_payment','credit_disbursement','credit_payment','penalty')),
 amount NUMERIC(18,2) NOT NULL CHECK (amount > 0),
 description TEXT NOT NULL DEFAULT '',
 created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS credits (
 id BIGSERIAL PRIMARY KEY,
 user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 account_id BIGINT NOT NULL REFERENCES accounts(id),
 principal NUMERIC(18,2) NOT NULL CHECK (principal > 0),
 annual_rate NUMERIC(8,4) NOT NULL CHECK (annual_rate > 0),
 months INT NOT NULL CHECK (months BETWEEN 1 AND 360),
 monthly_payment NUMERIC(18,2) NOT NULL CHECK (monthly_payment > 0),
 remaining NUMERIC(18,2) NOT NULL CHECK (remaining >= 0),
 status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active','closed')),
 created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS payment_schedules (
 id BIGSERIAL PRIMARY KEY,
 credit_id BIGINT NOT NULL REFERENCES credits(id) ON DELETE CASCADE,
 due_date DATE NOT NULL,
 amount NUMERIC(18,2) NOT NULL CHECK (amount > 0),
 status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','paid','overdue')),
 paid_at TIMESTAMPTZ,
 UNIQUE(credit_id,due_date)
);
CREATE INDEX IF NOT EXISTS idx_accounts_user ON accounts(user_id);
CREATE INDEX IF NOT EXISTS idx_tx_user_created ON transactions(user_id,created_at);
CREATE INDEX IF NOT EXISTS idx_schedule_due ON payment_schedules(status,due_date);
