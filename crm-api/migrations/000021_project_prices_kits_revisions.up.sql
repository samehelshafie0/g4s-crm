-- A fixed price list belongs to one project: only that project's quotes use it.
ALTER TABLE price_books ADD COLUMN opportunity_id uuid REFERENCES opportunities(id);
CREATE INDEX price_books_opportunity_idx ON price_books(opportunity_id) WHERE opportunity_id IS NOT NULL;

-- A kit is a named set of items and quantities. It names catalog items rather
-- than price book entries, because entries are rewritten on every save; the
-- price always comes from the book the kit belongs to.
CREATE TABLE price_book_kits (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 price_book_id uuid NOT NULL REFERENCES price_books(id) ON DELETE CASCADE,
 name varchar(200) NOT NULL,
 sort_order integer NOT NULL DEFAULT 0
);
CREATE UNIQUE INDEX price_book_kits_name_idx ON price_book_kits(price_book_id, lower(name));
CREATE TABLE price_book_kit_items (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 kit_id uuid NOT NULL REFERENCES price_book_kits(id) ON DELETE CASCADE,
 kind text NOT NULL,
 product_id uuid REFERENCES products(id),
 service_id uuid REFERENCES catalog_services(id),
 recurring_service_id uuid REFERENCES recurring_services(id),
 quantity numeric(15,2) NOT NULL CHECK (quantity > 0),
 sort_order integer NOT NULL DEFAULT 0,
 CONSTRAINT price_book_kit_one_item CHECK (
  (kind = 'product' AND product_id IS NOT NULL AND service_id IS NULL AND recurring_service_id IS NULL)
  OR (kind = 'service' AND service_id IS NOT NULL AND product_id IS NULL AND recurring_service_id IS NULL)
  OR (kind = 'recurring' AND recurring_service_id IS NOT NULL AND product_id IS NULL AND service_id IS NULL))
);
CREATE INDEX price_book_kit_items_kit_idx ON price_book_kit_items(kit_id);

-- The line a revised line was first copied from. When a revision of an accepted
-- quote is accepted, stock holds and orders follow their line through it.
-- No foreign key: a draft line may be rewritten or removed.
ALTER TABLE quote_line_items ADD COLUMN origin_line_id uuid;
