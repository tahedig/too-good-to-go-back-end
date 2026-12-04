-- Customer preferred location name (e.g. "تهران، ولیعصر") and coordinates.
ALTER TABLE users
    ADD COLUMN IF NOT EXISTS location_name TEXT,
    ADD COLUMN IF NOT EXISTS latitude      DOUBLE PRECISION,
    ADD COLUMN IF NOT EXISTS longitude     DOUBLE PRECISION;

ALTER TABLE users
    ADD CONSTRAINT users_lat_range_chk   CHECK (latitude IS NULL OR (latitude >= -90 AND latitude <= 90)),
    ADD CONSTRAINT users_lng_range_chk   CHECK (longitude IS NULL OR (longitude >= -180 AND longitude <= 180)),
    ADD CONSTRAINT users_coords_pair_chk CHECK ((latitude IS NULL) = (longitude IS NULL));

ALTER TABLE user_addresses
    ADD COLUMN IF NOT EXISTS city          TEXT,
    ADD COLUMN IF NOT EXISTS location_name TEXT,
    ADD COLUMN IF NOT EXISTS latitude      DOUBLE PRECISION,
    ADD COLUMN IF NOT EXISTS longitude     DOUBLE PRECISION;

ALTER TABLE user_addresses
    ADD CONSTRAINT user_addresses_lat_range_chk   CHECK (latitude IS NULL OR (latitude >= -90 AND latitude <= 90)),
    ADD CONSTRAINT user_addresses_lng_range_chk   CHECK (longitude IS NULL OR (longitude >= -180 AND longitude <= 180)),
    ADD CONSTRAINT user_addresses_coords_pair_chk CHECK ((latitude IS NULL) = (longitude IS NULL));
