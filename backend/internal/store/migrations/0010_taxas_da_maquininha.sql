-- Migração 0010 — a taxa da maquininha e o valor líquido de cada baixa.
--
-- Quando a cliente paga R$ 100 no cartão, não entram R$ 100 na conta do
-- ateliê: a maquininha fica com a sua parte e deposita o resto. O sistema só
-- conhecia o valor cheio, então o Financeiro mostrava um mês melhor do que o
-- mês realmente foi, e a diferença crescia junto com o movimento no cartão.
--
-- Três coisas entram aqui:
--
-- card_fees guarda a taxa, uma linha por forma de pagamento e número de
-- parcelas — a maquininha cobra uma taxa para o débito, outra para o crédito
-- à vista e uma para cada quantidade de parcelas. A porcentagem é guardada em
-- centésimos de por cento (3,15% = 315) pelo mesmo motivo que o dinheiro é
-- guardado em centavos: número inteiro não acumula erro de arredondamento.
-- Forma sem linha nenhuma — Pix, dinheiro — não tem taxa, e é por isso que a
-- tabela nasce vazia: taxa nenhuma até ela cadastrar as dela.
--
-- order_payments ganha as parcelas e um valor líquido opcional. O líquido é a
-- correção manual: quando o extrato da InfinitePay vier diferente da conta,
-- ela escreve o que caiu de verdade e esse número passa a valer. NULL quer
-- dizer "não corrigi", e aí vale a taxa cadastrada — é diferente de zero, que
-- seria uma baixa em que não entrou nada.
--
-- payment_net resolve essa escolha num lugar só, como a view order_totals já
-- faz com desconto e urgência. Quem precisa do líquido lê a view e não repete
-- a regra: o Financeiro, os Relatórios e a lista de pedidos mostram o mesmo
-- número porque leem a mesma conta.

-- +goose Up
CREATE TABLE IF NOT EXISTS card_fees (
  method       TEXT NOT NULL,
  installments INTEGER NOT NULL DEFAULT 1,
  percent_bp   INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (method, installments)
);

ALTER TABLE order_payments ADD COLUMN installments INTEGER NOT NULL DEFAULT 1;
ALTER TABLE order_payments ADD COLUMN net_cents INTEGER;

-- O arredondamento é o do comércio: meio centavo sobe. A taxa é calculada
-- sobre o valor cheio e subtraída dele, e não o líquido calculado direto, para
-- a soma das taxas bater com a soma dos líquidos até o último centavo.
CREATE VIEW IF NOT EXISTS payment_net AS
SELECT p.id                       AS payment_id,
       p.order_id                 AS order_id,
       p.value_cents              AS value_cents,
       CASE
         WHEN p.net_cents IS NOT NULL THEN MAX(p.value_cents - p.net_cents, 0)
         ELSE CAST(ROUND(p.value_cents * COALESCE(f.percent_bp, 0) / 10000.0) AS INTEGER)
       END                        AS fee_cents
FROM order_payments p
LEFT JOIN card_fees f
       ON f.method = p.method
      AND f.installments = p.installments;

-- +goose Down
DROP VIEW IF EXISTS payment_net;
ALTER TABLE order_payments DROP COLUMN net_cents;
ALTER TABLE order_payments DROP COLUMN installments;
DROP TABLE IF EXISTS card_fees;
