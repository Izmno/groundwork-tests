CREATE TABLE price_snapshots (
    day        date    NOT NULL,
    station_id integer NOT NULL,
    data       jsonb   NOT NULL,
    PRIMARY KEY (day, station_id)
);
