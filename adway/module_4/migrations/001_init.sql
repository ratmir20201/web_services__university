CREATE TABLE IF NOT EXISTS books (
    id               INTEGER GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    title            TEXT    NOT NULL CHECK (length(btrim(title)) > 0),
    author           TEXT    NOT NULL CHECK (length(btrim(author)) > 0),
    year             INTEGER NOT NULL CHECK (year BETWEEN 1 AND 2100),
    genre            TEXT    NOT NULL CHECK (length(btrim(genre)) > 0),
    total_copies     INTEGER NOT NULL CHECK (total_copies > 0),
    available_copies INTEGER NOT NULL,
    CONSTRAINT books_available_copies_check CHECK (available_copies BETWEEN 0 AND total_copies)
);

CREATE TABLE IF NOT EXISTS readers (
    id         INTEGER GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    first_name TEXT    NOT NULL CHECK (length(btrim(first_name)) > 0),
    last_name  TEXT    NOT NULL CHECK (length(btrim(last_name)) > 0),
    email      TEXT    NOT NULL,
    age        INTEGER NOT NULL CHECK (age BETWEEN 6 AND 120),
    is_active  BOOLEAN NOT NULL DEFAULT TRUE,
    CONSTRAINT readers_email_key UNIQUE (email)
);

CREATE TABLE IF NOT EXISTS loans (
    id          INTEGER GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    book_id     INTEGER     NOT NULL REFERENCES books (id) ON DELETE CASCADE,
    reader_id   INTEGER     NOT NULL REFERENCES readers (id) ON DELETE CASCADE,
    borrowed_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    due_date    TIMESTAMPTZ NOT NULL,
    returned_at TIMESTAMPTZ,
    is_returned BOOLEAN     NOT NULL DEFAULT FALSE,
    CONSTRAINT loans_due_date_check CHECK (due_date > borrowed_at),
    CONSTRAINT loans_returned_check CHECK (
        (is_returned AND returned_at IS NOT NULL) OR (NOT is_returned AND returned_at IS NULL)
    )
);

CREATE INDEX IF NOT EXISTS loans_book_id_idx ON loans (book_id);
CREATE INDEX IF NOT EXISTS loans_reader_active_idx ON loans (reader_id) WHERE NOT is_returned;

CREATE TABLE IF NOT EXISTS users (
    id            INTEGER GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    username      TEXT        NOT NULL,
    email         TEXT        NOT NULL,
    password_hash TEXT        NOT NULL,
    role          TEXT        NOT NULL DEFAULT 'USER',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT users_username_key UNIQUE (username),
    CONSTRAINT users_email_key UNIQUE (email),
    CONSTRAINT users_role_check CHECK (role IN ('USER', 'ADMIN'))
);
