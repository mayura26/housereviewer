CREATE TABLE IF NOT EXISTS rentals (
  id TEXT PRIMARY KEY,
  url TEXT NOT NULL,
  source TEXT NOT NULL,
  address TEXT,
  suburb TEXT,
  weekly_rent REAL,
  bedrooms REAL,
  bathrooms REAL,
  parking REAL,
  has_study INTEGER,
  furnished TEXT,
  availability TEXT,
  lease_duration TEXT,
  floor_area REAL,
  listing_title TEXT,
  listing_description TEXT,
  listing_json TEXT,
  raw_extract TEXT,
  scrape_status TEXT NOT NULL DEFAULT 'pending',
  scrape_error TEXT,
  inspection_date TEXT,
  inspection_booked INTEGER NOT NULL DEFAULT 0,
  inspection_status TEXT NOT NULL DEFAULT 'no',
  image_url TEXT,
  inspection_times TEXT,
  floor_plan_url TEXT,
  floor_plan_layout TEXT,
  notes TEXT,
  score REAL,
  score_provisional INTEGER NOT NULL DEFAULT 0,
  unmet_count INTEGER NOT NULL DEFAULT 0,
  missing_count INTEGER NOT NULL DEFAULT 0,
  recommendation TEXT,
  strengths TEXT,
  concerns TEXT,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  rank INTEGER
);

CREATE TABLE IF NOT EXISTS checklist_items (
  id TEXT PRIMARY KEY,
  rental_id TEXT NOT NULL,
  section TEXT NOT NULL,
  item_key TEXT NOT NULL,
  label TEXT NOT NULL,
  essential INTEGER NOT NULL DEFAULT 0,
  inspection_only INTEGER NOT NULL DEFAULT 0,
  status TEXT NOT NULL DEFAULT 'UNKNOWN',
  source TEXT NOT NULL DEFAULT 'listing',
  note TEXT,
  sort_order INTEGER NOT NULL DEFAULT 0,
  UNIQUE (rental_id, item_key),
  FOREIGN KEY (rental_id) REFERENCES rentals(id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS metrics (
  id TEXT PRIMARY KEY,
  rental_id TEXT NOT NULL,
  metric_key TEXT NOT NULL,
  label TEXT NOT NULL,
  value TEXT,
  unit TEXT,
  ideal TEXT,
  note TEXT,
  UNIQUE (rental_id, metric_key),
  FOREIGN KEY (rental_id) REFERENCES rentals(id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS flags (
  id TEXT PRIMARY KEY,
  rental_id TEXT NOT NULL,
  flag_type TEXT NOT NULL,
  item_key TEXT NOT NULL,
  label TEXT NOT NULL,
  reason TEXT NOT NULL,
  source TEXT NOT NULL,
  FOREIGN KEY (rental_id) REFERENCES rentals(id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS score_breakdown (
  rental_id TEXT PRIMARY KEY,
  space_layout REAL,
  location_commutes REAL,
  value_for_money REAL,
  light_outdoor REAL,
  condition_comfort REAL,
  building_amenities REAL,
  total REAL,
  provisional INTEGER NOT NULL DEFAULT 0,
  notes TEXT,
  updated_at TEXT NOT NULL,
  FOREIGN KEY (rental_id) REFERENCES rentals(id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS chat_threads (
  id TEXT PRIMARY KEY,
  title TEXT,
  rental_ids TEXT,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS chat_messages (
  id TEXT PRIMARY KEY,
  thread_id TEXT NOT NULL,
  role TEXT NOT NULL,
  content TEXT NOT NULL,
  created_at TEXT NOT NULL,
  FOREIGN KEY (thread_id) REFERENCES chat_threads(id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS furniture_items (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  width_m REAL NOT NULL,
  depth_m REAL NOT NULL,
  builtin INTEGER NOT NULL DEFAULT 0,
  sort_order INTEGER NOT NULL DEFAULT 0,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS floor_plan_images (
  rental_id TEXT PRIMARY KEY,
  content_type TEXT NOT NULL,
  data BLOB NOT NULL,
  updated_at TEXT NOT NULL,
  FOREIGN KEY (rental_id) REFERENCES rentals(id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_checklist_rental ON checklist_items(rental_id);
CREATE INDEX IF NOT EXISTS idx_metrics_rental ON metrics(rental_id);
CREATE INDEX IF NOT EXISTS idx_flags_rental ON flags(rental_id);
CREATE INDEX IF NOT EXISTS idx_chat_messages_thread ON chat_messages(thread_id);
