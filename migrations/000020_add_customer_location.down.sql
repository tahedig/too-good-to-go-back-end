ALTER TABLE user_addresses
    DROP CONSTRAINT IF EXISTS user_addresses_coords_pair_chk,
    DROP CONSTRAINT IF EXISTS user_addresses_lng_range_chk,
    DROP CONSTRAINT IF EXISTS user_addresses_lat_range_chk,
    DROP COLUMN IF EXISTS longitude,
    DROP COLUMN IF EXISTS latitude,
    DROP COLUMN IF EXISTS location_name,
    DROP COLUMN IF EXISTS city;

ALTER TABLE users
    DROP CONSTRAINT IF EXISTS users_coords_pair_chk,
    DROP CONSTRAINT IF EXISTS users_lng_range_chk,
    DROP CONSTRAINT IF EXISTS users_lat_range_chk,
    DROP COLUMN IF EXISTS longitude,
    DROP COLUMN IF EXISTS latitude,
    DROP COLUMN IF EXISTS location_name;
