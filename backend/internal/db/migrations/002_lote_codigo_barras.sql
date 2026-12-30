-- Add optional barcode column to lotes for camera/scanner lookup.
ALTER TABLE lotes ADD COLUMN codigo_barras TEXT;
CREATE INDEX IF NOT EXISTS idx_lotes_codigo_barras ON lotes(codigo_barras);
