-- +goose Up
-- Dev only: points both seeded tenants at the built-in mock receiver.
INSERT INTO webhook_endpoints (tenant_id, url, secret) VALUES
    ('foodfast', 'http://api:8080/mock-webhook/foodfast', 'foodfast-dev-secret'),
    ('shopkart', 'http://api:8080/mock-webhook/shopkart', 'shopkart-dev-secret')
ON CONFLICT (tenant_id) DO UPDATE SET
    url    = EXCLUDED.url,
    secret = EXCLUDED.secret;

-- +goose Down
DELETE FROM webhook_endpoints WHERE tenant_id IN ('foodfast', 'shopkart');