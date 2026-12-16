\restrict dbmate

-- Dumped from database version 16.16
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
-- Name: relayer_accounts; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.relayer_accounts (
    address text NOT NULL,
    next_nonce bigint DEFAULT 0 NOT NULL,
    leased_by text,
    lease_until timestamp with time zone,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT relayer_accounts_address_format CHECK ((address ~ '^0x[0-9a-f]{40}$'::text)),
    CONSTRAINT relayer_accounts_lease CHECK (((leased_by IS NULL) = (lease_until IS NULL))),
    CONSTRAINT relayer_accounts_next_nonce_range CHECK ((next_nonce >= 0))
);


--
-- Name: schema_migrations; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.schema_migrations (
    version character varying NOT NULL
);


--
-- Name: tx_attempts; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.tx_attempts (
    id bigint NOT NULL,
    request_id uuid NOT NULL,
    relayer_address text NOT NULL,
    relayer_nonce bigint NOT NULL,
    tx_hash text NOT NULL,
    raw_tx bytea NOT NULL,
    max_fee_per_gas numeric(78,0) NOT NULL,
    max_priority_fee_per_gas numeric(78,0) NOT NULL,
    status text DEFAULT 'PENDING'::text NOT NULL,
    sent_at timestamp with time zone,
    gas_used bigint,
    effective_gas_price numeric(78,0),
    block_number bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT tx_attempts_fees_range CHECK (((max_fee_per_gas >= (0)::numeric) AND (max_priority_fee_per_gas >= (0)::numeric) AND (max_priority_fee_per_gas <= max_fee_per_gas))),
    CONSTRAINT tx_attempts_receipt CHECK (
CASE
    WHEN (status = ANY (ARRAY['SUCCEEDED'::text, 'REVERTED'::text])) THEN ((gas_used IS NOT NULL) AND (effective_gas_price IS NOT NULL) AND (block_number IS NOT NULL))
    ELSE ((gas_used IS NULL) AND (effective_gas_price IS NULL) AND (block_number IS NULL))
END),
    CONSTRAINT tx_attempts_relayer_nonce_range CHECK ((relayer_nonce >= 0)),
    CONSTRAINT tx_attempts_status CHECK ((status = ANY (ARRAY['PENDING'::text, 'REPLACED'::text, 'SUCCEEDED'::text, 'REVERTED'::text, 'DROPPED'::text]))),
    CONSTRAINT tx_attempts_tx_hash_format CHECK ((tx_hash ~ '^0x[0-9a-f]{64}$'::text))
);


--
-- Name: tx_attempts_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.tx_attempts ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.tx_attempts_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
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
-- Name: relayer_accounts relayer_accounts_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.relayer_accounts
    ADD CONSTRAINT relayer_accounts_pkey PRIMARY KEY (address);


--
-- Name: schema_migrations schema_migrations_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.schema_migrations
    ADD CONSTRAINT schema_migrations_pkey PRIMARY KEY (version);


--
-- Name: tx_attempts tx_attempts_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.tx_attempts
    ADD CONSTRAINT tx_attempts_pkey PRIMARY KEY (id);


--
-- Name: tx_attempts tx_attempts_tx_hash_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.tx_attempts
    ADD CONSTRAINT tx_attempts_tx_hash_key UNIQUE (tx_hash);


--
-- Name: relay_requests_claimed_lease_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX relay_requests_claimed_lease_idx ON public.relay_requests USING btree (lease_until) WHERE (status = 'CLAIMED'::text);


--
-- Name: relay_requests_queued_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX relay_requests_queued_idx ON public.relay_requests USING btree (created_at, id) WHERE (status = 'QUEUED'::text);


--
-- Name: tx_attempts_nonce_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX tx_attempts_nonce_idx ON public.tx_attempts USING btree (relayer_address, relayer_nonce);


--
-- Name: tx_attempts_pending_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX tx_attempts_pending_idx ON public.tx_attempts USING btree (created_at) WHERE (status = 'PENDING'::text);


--
-- Name: tx_attempts_request_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX tx_attempts_request_idx ON public.tx_attempts USING btree (request_id);


--
-- Name: relay_requests relay_requests_set_updated_at; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER relay_requests_set_updated_at BEFORE UPDATE ON public.relay_requests FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();


--
-- Name: relayer_accounts relayer_accounts_set_updated_at; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER relayer_accounts_set_updated_at BEFORE UPDATE ON public.relayer_accounts FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();


--
-- Name: tx_attempts tx_attempts_set_updated_at; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER tx_attempts_set_updated_at BEFORE UPDATE ON public.tx_attempts FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();


--
-- Name: tx_attempts tx_attempts_relayer_address_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.tx_attempts
    ADD CONSTRAINT tx_attempts_relayer_address_fkey FOREIGN KEY (relayer_address) REFERENCES public.relayer_accounts(address);


--
-- Name: tx_attempts tx_attempts_request_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.tx_attempts
    ADD CONSTRAINT tx_attempts_request_id_fkey FOREIGN KEY (request_id) REFERENCES public.relay_requests(id);


--
-- PostgreSQL database dump complete
--

\unrestrict dbmate


--
-- Dbmate schema migrations
--

INSERT INTO public.schema_migrations (version) VALUES
    ('20261210162750'),
    ('20261216090000');
