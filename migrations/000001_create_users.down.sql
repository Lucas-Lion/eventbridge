BEGIN;

DO $$
BEGIN
    IF current_database() <> 'eventbridge_test'
        OR current_user <> 'eventbridge_test'
        OR COALESCE(current_setting('eventbridge.test_run_id', true), '') = '' THEN
        RAISE EXCEPTION 'rollback requires an isolated integration database';
    END IF;

    LOCK TABLE public.users IN ACCESS EXCLUSIVE MODE;
    IF EXISTS (SELECT 1 FROM public.users) THEN
        RAISE EXCEPTION 'cannot drop a nonempty users table';
    END IF;
    DROP TABLE public.users RESTRICT;
END;
$$;

COMMIT;
