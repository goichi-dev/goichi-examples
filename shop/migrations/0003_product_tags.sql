ALTER TABLE products ADD COLUMN tags JSONB NOT NULL DEFAULT '[]';
UPDATE products SET tags = '["drink"]' WHERE code IN ('tea', 'coffee');
UPDATE products SET tags = '["dessert"]' WHERE code = 'cake';
