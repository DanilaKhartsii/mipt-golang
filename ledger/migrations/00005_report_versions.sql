-- +goose Up
-- Ноль соответствует старым расходам без account_id.
CREATE TABLE report_versions (
    account_id BIGINT PRIMARY KEY,
    version BIGINT NOT NULL
);

-- +goose StatementBegin
CREATE FUNCTION advance_report_version() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO report_versions (account_id, version)
    VALUES (COALESCE(NEW.account_id, 0), 1)
    ON CONFLICT (account_id) DO UPDATE SET version = report_versions.version + 1;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER expense_report_version AFTER INSERT ON expenses
FOR EACH ROW EXECUTE FUNCTION advance_report_version();

-- +goose Down
DROP TRIGGER expense_report_version ON expenses;
DROP FUNCTION advance_report_version();
DROP TABLE report_versions;
