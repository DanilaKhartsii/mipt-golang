-- +goose Up
ALTER TABLE budgets ADD COLUMN account_id BIGINT REFERENCES accounts(id);
ALTER TABLE expenses ADD COLUMN account_id BIGINT REFERENCES accounts(id);
ALTER TABLE budgets DROP CONSTRAINT budgets_category_key;
ALTER TABLE budgets ADD CONSTRAINT budgets_account_category UNIQUE NULLS NOT DISTINCT (account_id, category);
CREATE INDEX expenses_account_category_date ON expenses (account_id, category, date);

-- +goose Down
ALTER TABLE budgets ADD CONSTRAINT budgets_category_key UNIQUE (category);
ALTER TABLE budgets DROP CONSTRAINT budgets_account_category;
DROP INDEX expenses_account_category_date;
ALTER TABLE expenses DROP COLUMN account_id;
ALTER TABLE budgets DROP COLUMN account_id;
