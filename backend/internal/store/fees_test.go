package store

import "testing"

// A taxa da maquininha não muda o que a cliente deve — muda o que entra na
// conta do ateliê. Os testes daqui cobrem essa separação, que é a parte fácil
// de quebrar: basta alguém somar o líquido no lugar do pago para o sistema
// passar a cobrar da cliente a taxa do cartão.

func taxasDeTeste(t *testing.T, s *Store, fees ...CardFee) {
	t.Helper()
	if _, err := s.SaveFees(fees); err != nil {
		t.Fatalf("gravando as taxas: %v", err)
	}
}

// TestSemTaxaCadastradaOLiquidoEOValorCheio é o estado em que o ateliê fica
// enquanto a Maria não cadastra as taxas dela: nada pode mudar de número.
func TestSemTaxaCadastradaOLiquidoEOValorCheio(t *testing.T) {
	s := bancoDeTeste(t)
	pedido := pedidoDeTeste(t, s, 10000)

	pedido, err := s.CreatePayment(Payment{
		OrderID: pedido.ID, Date: "2026-10-20", ValueCents: 10000,
		Method: "Cartão de crédito",
	})
	if err != nil {
		t.Fatalf("lançando o pagamento: %v", err)
	}

	if pedido.FeeCents != 0 {
		t.Errorf("taxa %d, esperava 0 sem taxa cadastrada", pedido.FeeCents)
	}
	if pedido.NetCents != 10000 {
		t.Errorf("líquido %d, esperava 10000", pedido.NetCents)
	}
}

// TestTaxaDescontaDoLiquidoENaoDoSaldo é a regra central: quem pagou 100 no
// cartão quitou 100 do pedido, mesmo que só 96,85 tenham caído na conta. A
// taxa é custo do ateliê, não dívida da cliente.
func TestTaxaDescontaDoLiquidoENaoDoSaldo(t *testing.T) {
	s := bancoDeTeste(t)
	taxasDeTeste(t, s, CardFee{Method: "Cartão de crédito", Installments: 1, PercentBp: 315})

	pedido := pedidoDeTeste(t, s, 10000)
	pedido, err := s.CreatePayment(Payment{
		OrderID: pedido.ID, Date: "2026-10-20", ValueCents: 10000,
		Method: "Cartão de crédito", Installments: 1,
	})
	if err != nil {
		t.Fatalf("lançando o pagamento: %v", err)
	}

	if pedido.PaidCents != 10000 {
		t.Errorf("pago %d, esperava 10000: a taxa não abate do que a cliente pagou", pedido.PaidCents)
	}
	if pedido.BalanceCents != 0 {
		t.Errorf("saldo %d, esperava 0: o pedido está quitado", pedido.BalanceCents)
	}
	if !pedido.Paid {
		t.Error("o pedido pago no cartão tem de constar como pago")
	}
	if pedido.FeeCents != 315 {
		t.Errorf("taxa %d, esperava 315 (3,15%% de 100,00)", pedido.FeeCents)
	}
	if pedido.NetCents != 9685 {
		t.Errorf("líquido %d, esperava 9685", pedido.NetCents)
	}
}

// TestTaxaDependeDasParcelas: a maquininha cobra por número de parcelas, e é
// por isso que a baixa guarda em quantas vezes foi.
func TestTaxaDependeDasParcelas(t *testing.T) {
	s := bancoDeTeste(t)
	taxasDeTeste(t, s,
		CardFee{Method: "Cartão de crédito", Installments: 1, PercentBp: 315},
		CardFee{Method: "Cartão de crédito", Installments: 3, PercentBp: 600},
	)

	pedido := pedidoDeTeste(t, s, 20000)
	pedido, err := s.CreatePayment(Payment{
		OrderID: pedido.ID, Date: "2026-10-20", ValueCents: 20000,
		Method: "Cartão de crédito", Installments: 3,
	})
	if err != nil {
		t.Fatalf("lançando o pagamento: %v", err)
	}

	if pedido.FeeCents != 1200 {
		t.Errorf("taxa %d, esperava 1200 (6%% de 200,00 em 3x)", pedido.FeeCents)
	}
}

// TestLiquidoCorrigidoAMaoVenceATaxaCadastrada: quando o extrato vem
// diferente da conta, vale o extrato.
func TestLiquidoCorrigidoAMaoVenceATaxaCadastrada(t *testing.T) {
	s := bancoDeTeste(t)
	taxasDeTeste(t, s, CardFee{Method: "Cartão de débito", Installments: 1, PercentBp: 137})

	liquido := int64(9900)
	pedido := pedidoDeTeste(t, s, 10000)
	pedido, err := s.CreatePayment(Payment{
		OrderID: pedido.ID, Date: "2026-10-20", ValueCents: 10000,
		Method: "Cartão de débito", NetOverrideCents: &liquido,
	})
	if err != nil {
		t.Fatalf("lançando o pagamento: %v", err)
	}

	if pedido.NetCents != 9900 {
		t.Errorf("líquido %d, esperava 9900: a correção manual vence a taxa", pedido.NetCents)
	}
	if pedido.FeeCents != 100 {
		t.Errorf("taxa %d, esperava 100", pedido.FeeCents)
	}
	if pedido.PaidCents != 10000 {
		t.Errorf("pago %d, esperava 10000", pedido.PaidCents)
	}
}

// TestLiquidoCorrigidoParaZeroNaoViraTaxaCadastrada separa "não corrigi" de
// "não entrou nada". São o NULL e o zero da coluna, e tratá-los como a mesma
// coisa faria a correção de zero sumir sem aviso.
func TestLiquidoCorrigidoParaZeroNaoViraTaxaCadastrada(t *testing.T) {
	s := bancoDeTeste(t)
	taxasDeTeste(t, s, CardFee{Method: "Cartão de crédito", Installments: 1, PercentBp: 315})

	zero := int64(0)
	pedido := pedidoDeTeste(t, s, 10000)
	pedido, err := s.CreatePayment(Payment{
		OrderID: pedido.ID, Date: "2026-10-20", ValueCents: 10000,
		Method: "Cartão de crédito", NetOverrideCents: &zero,
	})
	if err != nil {
		t.Fatalf("lançando o pagamento: %v", err)
	}

	if pedido.NetCents != 0 {
		t.Errorf("líquido %d, esperava 0: foi o que ela corrigiu à mão", pedido.NetCents)
	}
	if pedido.FeeCents != 10000 {
		t.Errorf("taxa %d, esperava 10000", pedido.FeeCents)
	}
}

// TestTaxaSoValeParaAFormaCadastrada: o pedido pago metade no Pix e metade no
// crédito só tem taxa na metade do crédito.
func TestTaxaSoValeParaAFormaCadastrada(t *testing.T) {
	s := bancoDeTeste(t)
	taxasDeTeste(t, s, CardFee{Method: "Cartão de crédito", Installments: 1, PercentBp: 315})

	pedido := pedidoDeTeste(t, s, 20000)
	if _, err := s.CreatePayment(Payment{
		OrderID: pedido.ID, Date: "2026-10-20", ValueCents: 10000, Method: "Pix",
	}); err != nil {
		t.Fatalf("lançando o Pix: %v", err)
	}
	pedido, err := s.CreatePayment(Payment{
		OrderID: pedido.ID, Date: "2026-10-21", ValueCents: 10000,
		Method: "Cartão de crédito",
	})
	if err != nil {
		t.Fatalf("lançando o cartão: %v", err)
	}

	if pedido.FeeCents != 315 {
		t.Errorf("taxa %d, esperava 315: só a metade do cartão paga taxa", pedido.FeeCents)
	}
	if pedido.NetCents != 19685 {
		t.Errorf("líquido %d, esperava 19685", pedido.NetCents)
	}
}

// TestRelatorioSeparaOBrutoDoLiquido: o fechamento do mês mostra as duas
// contas, e a diferença entre elas é exatamente o que a maquininha levou.
func TestRelatorioSeparaOBrutoDoLiquido(t *testing.T) {
	s := bancoDeTeste(t)
	taxasDeTeste(t, s, CardFee{Method: "Cartão de crédito", Installments: 1, PercentBp: 315})

	pedido := pedidoDeTeste(t, s, 10000)
	if _, err := s.CreatePayment(Payment{
		OrderID: pedido.ID, Date: "2026-10-20", ValueCents: 10000,
		Method: "Cartão de crédito",
	}); err != nil {
		t.Fatalf("lançando o pagamento: %v", err)
	}

	rep, err := s.Report("2026-10-01", "2026-10-31")
	if err != nil {
		t.Fatalf("montando o relatório: %v", err)
	}

	if rep.PaidCents != 10000 {
		t.Errorf("pago %d, esperava 10000", rep.PaidCents)
	}
	if rep.CardFeeCents != 315 {
		t.Errorf("taxa %d, esperava 315", rep.CardFeeCents)
	}
	if rep.NetPaidCents != 9685 {
		t.Errorf("pago líquido %d, esperava 9685", rep.NetPaidCents)
	}
	if rep.ResultCents-rep.NetResultCents != rep.CardFeeCents {
		t.Errorf("a diferença entre os dois resultados (%d) devia ser a taxa (%d)",
			rep.ResultCents-rep.NetResultCents, rep.CardFeeCents)
	}
}

// TestTaxaZeroNaoEGravada: zero é o padrão de quem não tem linha, e guardar
// as duas coisas encheria a tabela de linhas que não querem dizer nada.
func TestTaxaZeroNaoEGravada(t *testing.T) {
	s := bancoDeTeste(t)
	fees, err := s.SaveFees([]CardFee{
		{Method: "Cartão de débito", Installments: 1, PercentBp: 0},
		{Method: "Cartão de crédito", Installments: 1, PercentBp: 315},
	})
	if err != nil {
		t.Fatalf("gravando as taxas: %v", err)
	}
	if len(fees) != 1 {
		t.Fatalf("esperava 1 taxa gravada, veio %d", len(fees))
	}
	if fees[0].Method != "Cartão de crédito" {
		t.Errorf("gravou %q, esperava a do crédito", fees[0].Method)
	}
}

// TestBackupLevaEDevolveAsTaxas: restaurar um backup não pode fazer a Maria
// cadastrar as porcentagens de novo, nem perder a correção manual de uma baixa.
func TestBackupLevaEDevolveAsTaxas(t *testing.T) {
	s := bancoDeTeste(t)
	taxasDeTeste(t, s, CardFee{Method: "Cartão de crédito", Installments: 2, PercentBp: 450})

	liquido := int64(9000)
	pedido := pedidoDeTeste(t, s, 10000)
	if _, err := s.CreatePayment(Payment{
		OrderID: pedido.ID, Date: "2026-10-20", ValueCents: 10000,
		Method: "Cartão de crédito", Installments: 2, NetOverrideCents: &liquido,
	}); err != nil {
		t.Fatalf("lançando o pagamento: %v", err)
	}

	backup, err := s.Export()
	if err != nil {
		t.Fatalf("exportando: %v", err)
	}
	if len(backup.CardFees) != 1 {
		t.Fatalf("o backup levou %d taxas, esperava 1", len(backup.CardFees))
	}

	if err := s.Import(backup); err != nil {
		t.Fatalf("restaurando: %v", err)
	}

	fees, err := s.ListFees()
	if err != nil {
		t.Fatalf("lendo as taxas: %v", err)
	}
	if len(fees) != 1 || fees[0].PercentBp != 450 || fees[0].Installments != 2 {
		t.Errorf("taxas depois de restaurar: %+v", fees)
	}

	pedidos, err := s.ListOrders()
	if err != nil {
		t.Fatalf("lendo os pedidos: %v", err)
	}
	if len(pedidos) != 1 {
		t.Fatalf("esperava 1 pedido, veio %d", len(pedidos))
	}
	if pedidos[0].NetCents != 9000 {
		t.Errorf("líquido %d depois de restaurar, esperava 9000", pedidos[0].NetCents)
	}
	if pg := pedidos[0].Payments; len(pg) != 1 || pg[0].Installments != 2 {
		t.Errorf("as parcelas não voltaram do backup: %+v", pg)
	}
}

// TestBackupAntigoNaoApagaAsTaxas: arquivo gerado antes das taxas existirem
// não traz a lista, e restaurá-lo não pode zerar o que ela cadastrou.
func TestBackupAntigoNaoApagaAsTaxas(t *testing.T) {
	s := bancoDeTeste(t)
	taxasDeTeste(t, s, CardFee{Method: "Cartão de crédito", Installments: 1, PercentBp: 315})

	backup, err := s.Export()
	if err != nil {
		t.Fatalf("exportando: %v", err)
	}
	backup.Version = 2
	backup.CardFees = nil

	if err := s.Import(backup); err != nil {
		t.Fatalf("restaurando: %v", err)
	}

	fees, err := s.ListFees()
	if err != nil {
		t.Fatalf("lendo as taxas: %v", err)
	}
	if len(fees) != 1 {
		t.Errorf("as taxas sumiram ao restaurar um backup antigo: %+v", fees)
	}
}
