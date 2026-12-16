\restrict dbmate

-- Dumped from database version 16.15
-- Dumped by pg_dump version 18.7

SET statement_timeout = 0;
SET lock_timeout = 0;
SET idle_in_transaction_session_timeout = 0;
SET transaction_timeout = 0;
SET client_encoding = 'UTF8';
SET standard_conforming_strings = on;
SELECT pg_catalog.set_config('search_path', '', false);
SET check_function_bodies = false;
SET xmloption = content;
SET client_min_messages = warning;
SET row_security = off;

--
-- Name: set_updated_at(); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.set_updated_at() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    NEW.updated_at := now();
    RETURN NEW;
END;
$$;


SET default_tablespace = '';

SET default_table_access_method = heap;

--
-- Name: relay_requests; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.relay_requests (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    signer text NOT NULL,
    forwarder_nonce numeric(78,0) NOT NULL,
    target text NOT NULL,
    value numeric(78,0) DEFAULT 0 NOT NULL,
    gas bigint NOT NULL,
    deadline bigint NOT NULL,
    data bytea NOT NULL,
    signature bytea NOT NULL,
    policy_id bigint NOT NULL,
    reserved_wei numeric(78,0) NOT NULL,
    status text DEFAULT 'QUEUED'::text NOT NULL,
    claimed_by text,
    lease_until timestamp with time zone,
    last_error text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT relay_requests_deadline_uint48 CHECK (((deadline >= 0) AND (deadline <= '281474976710655'::bigint))),
    CONSTRAINT relay_requests_forwarder_nonce_range CHECK ((forwarder_nonce >= (0)::numeric)),
    CONSTRAINT relay_requests_gas_positive CHECK ((gas > 0)),
    CONSTRAINT relay_requests_lease CHECK (
CASE status
    WHEN 'QUEUED'::text THEN ((claimed_by IS NULL) AND (lease_until IS NULL))
    WHEN 'CLAIMED'::text THEN ((claimed_by IS NOT NULL) AND (lease_until IS NOT NULL))
    ELSE true
END),
    CONSTRAINT relay_requests_reserved_wei_range CHECK ((reserved_wei >= (0)::numeric)),
    CONSTRAINT relay_requests_signature_length CHECK ((octet_length(signature) = 65)),
    CONSTRAINT relay_requests_signer_format CHECK ((signer ~ '^0x[0-9a-f]{40}$'::text)),
    CONSTRAINT relay_requests_status CHECK ((status = ANY (ARRAY['QUEUED'::text, 'CLAIMED'::text, 'SUBMITTED'::text, 'FAILED'::text, 'DROPPED'::text]))),
    CONSTRAINT relay_requests_target_format CHECK ((target ~ '^0x[0-9a-f]{40}$'::text)),
    CONSTRAINT relay_requests_value_zero CHECK ((value = (0)::numeric))
);


--
-- Name: schema_migrations; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.schema_migrations (
    version character varying NOT NULL
);


--
-- Name: relay_requests relay_requests_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.relay_requests
    ADD CONSTRAINT relay_requests_pkey PRIMARY KEY (id);


--
-- Name: relay_requests relay_requests_signer_nonce_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.relay_requests
    ADD CONSTRAINT relay_requests_signer_nonce_key UNIQUE (signer, forwarder_nonce);


--
-- Name: schema_migrations schema_migrations_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.schema_migrations
    ADD CONSTRAINT schema_migrations_pkey PRIMARY KEY (version);


--
-- Name: relay_requests_claimed_lease_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX relay_requests_claimed_lease_idx ON public.relay_requests USING btree (lease_until) WHERE (status = 'CLAIMED'::text);


--
-- Name: relay_requests_queued_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX relay_requests_queued_idx ON public.relay_requests USING btree (created_at, id) WHERE (status = 'QUEUED'::text);


--
-- Name: relay_requests relay_requests_set_updated_at; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER relay_requests_set_updated_at BEFORE UPDATE ON public.relay_requests FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();


--
-- PostgreSQL database dump complete
--

\unrestrict dbmate


--
-- Dbmate schema migrations
--

INSERT INTO public.schema_migrations (version) VALUES
    ('20261210162750');
