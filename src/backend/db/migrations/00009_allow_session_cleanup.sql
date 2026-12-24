-- +goose Up
ALTER TABLE public.session_tokens
    DROP CONSTRAINT session_tokens_session_id_fkey,
    ADD CONSTRAINT session_tokens_session_id_fkey
        FOREIGN KEY (session_id) REFERENCES public.sessions (id) ON DELETE CASCADE;


CREATE INDEX session_tokens_session_id_idx ON public.session_tokens (session_id);
CREATE INDEX sessions_user_id_idx ON public.sessions (user_id);


GRANT DELETE ON TABLE public.sessions TO easyground_app;

-- +goose Down
REVOKE DELETE ON TABLE public.sessions FROM easyground_app;
DROP INDEX public.sessions_user_id_idx;
DROP INDEX public.session_tokens_session_id_idx;
ALTER TABLE public.session_tokens
    DROP CONSTRAINT session_tokens_session_id_fkey,
    ADD CONSTRAINT session_tokens_session_id_fkey
        FOREIGN KEY (session_id) REFERENCES public.sessions (id);