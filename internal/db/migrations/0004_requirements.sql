-- 0004_requirements: The Idea, requirements, user stories, acceptance criteria (PRD §4.3).
CREATE TABLE project_ideas (
    id                          TEXT PRIMARY KEY,
    project_id                  TEXT NOT NULL UNIQUE REFERENCES projects(id) ON DELETE CASCADE,
    what_to_build               TEXT NOT NULL DEFAULT '',
    problem                     TEXT NOT NULL DEFAULT '',
    solution                    TEXT NOT NULL DEFAULT '',
    expected_outcome            TEXT NOT NULL DEFAULT '',
    description                 TEXT NOT NULL DEFAULT '',
    target_users                TEXT NOT NULL DEFAULT '',
    business_objectives         TEXT NOT NULL DEFAULT '',
    scope                       TEXT NOT NULL DEFAULT '',
    out_of_scope                TEXT NOT NULL DEFAULT '',
    constraints                 TEXT NOT NULL DEFAULT '',
    assumptions                 TEXT NOT NULL DEFAULT '',
    risks                       TEXT NOT NULL DEFAULT '',
    functional_requirements     TEXT NOT NULL DEFAULT '',
    non_functional_requirements TEXT NOT NULL DEFAULT '',
    created_at                  TEXT NOT NULL,
    updated_at                  TEXT NOT NULL
);

CREATE TABLE requirements (
    id          TEXT PRIMARY KEY,
    project_id  TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    title       TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    kind        TEXT NOT NULL CHECK (kind IN ('functional', 'nonfunctional', 'constraint', 'assumption', 'risk', 'scope')),
    status      TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'approved', 'rejected', 'superseded')),
    source      TEXT NOT NULL DEFAULT 'user' CHECK (source IN ('user', 'ai')),
    version     INTEGER NOT NULL DEFAULT 1 CHECK (version >= 1),
    created_at  TEXT NOT NULL,
    updated_at  TEXT NOT NULL
);
CREATE INDEX idx_requirements_project_status ON requirements(project_id, status);

CREATE TABLE user_stories (
    id             TEXT PRIMARY KEY,
    project_id     TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    requirement_id TEXT REFERENCES requirements(id) ON DELETE SET NULL,
    title          TEXT NOT NULL DEFAULT '',
    as_a           TEXT NOT NULL DEFAULT '',
    i_want         TEXT NOT NULL DEFAULT '',
    so_that        TEXT NOT NULL DEFAULT '',
    priority       TEXT NOT NULL DEFAULT 'medium' CHECK (priority IN ('low', 'medium', 'high', 'critical')),
    status         TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'approved', 'rejected', 'superseded')),
    source         TEXT NOT NULL DEFAULT 'user' CHECK (source IN ('user', 'ai')),
    version        INTEGER NOT NULL DEFAULT 1 CHECK (version >= 1),
    created_at     TEXT NOT NULL,
    updated_at     TEXT NOT NULL
);
CREATE INDEX idx_user_stories_project ON user_stories(project_id, status);
CREATE INDEX idx_user_stories_requirement ON user_stories(requirement_id);

-- Kolom given_text/when_text/then_text mewakili given/when/then (keyword SQL).
CREATE TABLE acceptance_criteria (
    id             TEXT PRIMARY KEY,
    project_id     TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    requirement_id TEXT REFERENCES requirements(id) ON DELETE CASCADE,
    story_id       TEXT REFERENCES user_stories(id) ON DELETE CASCADE,
    given_text     TEXT NOT NULL DEFAULT '',
    when_text      TEXT NOT NULL DEFAULT '',
    then_text      TEXT NOT NULL DEFAULT '',
    status         TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'approved', 'rejected', 'superseded')),
    source         TEXT NOT NULL DEFAULT 'user' CHECK (source IN ('user', 'ai')),
    version        INTEGER NOT NULL DEFAULT 1 CHECK (version >= 1),
    created_at     TEXT NOT NULL,
    updated_at     TEXT NOT NULL
);
CREATE INDEX idx_acceptance_criteria_project ON acceptance_criteria(project_id);
CREATE INDEX idx_acceptance_criteria_requirement ON acceptance_criteria(requirement_id);
CREATE INDEX idx_acceptance_criteria_story ON acceptance_criteria(story_id);
