-- Purchases made from the admin panel to check the payment flow; kept out of revenue analytics.
ALTER TABLE purchases ADD COLUMN IF NOT EXISTS is_test boolean NOT NULL DEFAULT false;
