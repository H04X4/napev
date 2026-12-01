-- YooMoney app keys can be entered in the admin panel; the secret is stored sealed.
ALTER TABLE settings ADD COLUMN IF NOT EXISTS yoomoney_client_id text NOT NULL DEFAULT '';
ALTER TABLE settings ADD COLUMN IF NOT EXISTS yoomoney_client_secret text NOT NULL DEFAULT '';
