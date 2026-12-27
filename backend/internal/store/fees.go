package store

import "database/sql"

// As taxas da maquininha.
//
// Uma linha por forma de pagamento e número de parcelas. A tabela nasce vazia
// e taxa que não está lá é taxa zero: enquanto a Maria não cadastrar as dela,
// o líquido é igual ao bruto e nada no sistema muda de número. É de propósito
// — a taxa é a que o contrato dela com a maquininha diz, e um valor chutado
// aqui apareceria como se fosse o dela no fechamento do mês.

// ListFees devolve as taxas cadastradas, na ordem em que a tela as mostra.
func (s *Store) ListFees() ([]CardFee, error) {
	rows, err := s.db.Query(
		`SELECT method, installments, percent_bp FROM card_fees
		 ORDER BY method, installments`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []CardFee{}
	for rows.Next() {
		var f CardFee
		if err := rows.Scan(&f.Method, &f.Installments, &f.PercentBp); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// SaveFees troca a tabela inteira pelas taxas recebidas, numa transação só.
//
// Substituir tudo, e não alterar linha a linha, é o que faz a tela de taxas
// ser o retrato do que vale: a forma que sumir da lista perde a taxa, em vez
// de ficar uma linha órfã no banco cobrando uma porcentagem que ninguém vê
// mais na tela.
//
// Taxa zero não é gravada. Zero é o padrão de quem não tem linha, e guardar
// as duas coisas deixaria a tabela cheia de linhas que não querem dizer nada.
func (s *Store) SaveFees(fees []CardFee) ([]CardFee, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`DELETE FROM card_fees`); err != nil {
		return nil, err
	}
	for _, f := range fees {
		if f.PercentBp <= 0 {
			continue
		}
		if _, err := tx.Exec(
			`INSERT INTO card_fees (method, installments, percent_bp) VALUES (?, ?, ?)
			 ON CONFLICT (method, installments) DO UPDATE SET percent_bp = excluded.percent_bp`,
			f.Method, f.Installments, f.PercentBp,
		); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.ListFees()
}

// restoreFees devolve as taxas que vieram do backup.
//
// Arquivo gerado antes das taxas existirem não traz a lista: nesse caso as
// taxas atuais ficam como estão. Restaurar um backup de outubro não é motivo
// para ela ter de cadastrar as porcentagens de novo.
func restoreFees(tx *sql.Tx, fees []CardFee) error {
	if fees == nil {
		return nil
	}
	if _, err := tx.Exec(`DELETE FROM card_fees`); err != nil {
		return err
	}
	for _, f := range fees {
		if f.PercentBp <= 0 {
			continue
		}
		if _, err := tx.Exec(
			`INSERT INTO card_fees (method, installments, percent_bp) VALUES (?, ?, ?)
			 ON CONFLICT (method, installments) DO UPDATE SET percent_bp = excluded.percent_bp`,
			f.Method, f.Installments, f.PercentBp,
		); err != nil {
			return err
		}
	}
	return nil
}
