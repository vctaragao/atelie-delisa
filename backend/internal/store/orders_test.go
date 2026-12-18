package store

import (
	"errors"
	"path/filepath"
	"testing"
)

func bancoDeTeste(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "atelie.db"))
	if err != nil {
		t.Fatalf("abrindo o banco de teste: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

// TestHorarioDeEntregaSobreviveAoCicloCompleto segue a hora combinada com a
// cliente por todos os caminhos em que ela pode se perder: a gravação, a
// releitura, a edição do pedido e o backup. Era o campo novo da agenda, e um
// INSERT esquecido em qualquer um desses pontos devolveria o pedido com o
// horário em branco sem erro nenhum.
func TestHorarioDeEntregaSobreviveAoCicloCompleto(t *testing.T) {
	s := bancoDeTeste(t)

	cliente, err := s.CreateClient(Client{Name: "Dona Delisa"})
	if err != nil {
		t.Fatalf("criando cliente: %v", err)
	}

	pedido, err := s.CreateOrder(Order{
		ClientID: cliente.ID,
		Date:     "2026-10-22",
		Due:      "2026-10-24",
		DueTime:  "14:30",
		Status:   "Em produção",
		Items:    []OrderItem{{Name: "Bainha de calça", Qty: 2, PriceCents: 2500}},
	})
	if err != nil {
		t.Fatalf("criando pedido: %v", err)
	}
	if pedido.DueTime != "14:30" {
		t.Fatalf("o pedido criado veio com horário %q, esperava 14:30", pedido.DueTime)
	}

	lido, err := s.GetOrder(pedido.ID)
	if err != nil {
		t.Fatalf("relendo o pedido: %v", err)
	}
	if lido.DueTime != "14:30" {
		t.Errorf("relendo o pedido veio %q, esperava 14:30", lido.DueTime)
	}

	lido.DueTime = "09:00"
	atualizado, err := s.UpdateOrder(lido.ID, lido)
	if err != nil {
		t.Fatalf("atualizando o pedido: %v", err)
	}
	if atualizado.DueTime != "09:00" {
		t.Errorf("depois de editar veio %q, esperava 09:00", atualizado.DueTime)
	}

	backup, err := s.Export()
	if err != nil {
		t.Fatalf("exportando o backup: %v", err)
	}
	if err := s.Import(backup); err != nil {
		t.Fatalf("restaurando o backup: %v", err)
	}
	restaurado, err := s.GetOrder(pedido.ID)
	if err != nil {
		t.Fatalf("relendo o pedido restaurado: %v", err)
	}
	if restaurado.DueTime != "09:00" {
		t.Errorf("o backup devolveu o horário %q, esperava 09:00", restaurado.DueTime)
	}
}

// TestProximasEntregasOrdenamPelaHoraDoDia garante a ordem que a agenda e o
// Dashboard mostram: dentro do mesmo dia manda a hora, e quem não marcou hora
// fica no fim do dia — não na frente de quem tem horário combinado.
func TestProximasEntregasOrdenamPelaHoraDoDia(t *testing.T) {
	s := bancoDeTeste(t)

	cliente, err := s.CreateClient(Client{Name: "Dona Delisa"})
	if err != nil {
		t.Fatalf("criando cliente: %v", err)
	}

	criar := func(due, hora string) {
		t.Helper()
		_, err := s.CreateOrder(Order{
			ClientID: cliente.ID,
			Date:     "2026-10-22",
			Due:      due,
			DueTime:  hora,
			Status:   "Em produção",
			Items:    []OrderItem{{Name: "Bainha", Qty: 1, PriceCents: 2500}},
		})
		if err != nil {
			t.Fatalf("criando pedido de %s %s: %v", due, hora, err)
		}
	}

	criar("2026-10-24", "")
	criar("2026-10-24", "16:00")
	criar("2026-10-24", "08:15")
	criar("2026-10-23", "11:00")

	sum, err := s.Summary()
	if err != nil {
		t.Fatalf("calculando o resumo: %v", err)
	}

	esperado := []struct{ due, hora string }{
		{"2026-10-23", "11:00"},
		{"2026-10-24", "08:15"},
		{"2026-10-24", "16:00"},
		{"2026-10-24", ""},
	}
	if len(sum.UpcomingOrders) != len(esperado) {
		t.Fatalf("esperava %d entregas próximas, veio %d", len(esperado), len(sum.UpcomingOrders))
	}
	for i, e := range esperado {
		got := sum.UpcomingOrders[i]
		if got.Due != e.due || got.DueTime != e.hora {
			t.Errorf("posição %d: veio %s %q, esperava %s %q", i, got.Due, got.DueTime, e.due, e.hora)
		}
	}
}

// TestDescontoEUrgenciaFechamAConta fixa a conta do pedido, que é o número
// que a cliente paga e o que entra no financeiro. Cada caso traz o subtotal
// dos serviços e o que sobra depois do desconto e do acréscimo de urgência.
func TestDescontoEUrgenciaFechamAConta(t *testing.T) {
	s := bancoDeTeste(t)

	cliente, err := s.CreateClient(Client{Name: "Dona Delisa"})
	if err != nil {
		t.Fatalf("criando cliente: %v", err)
	}

	casos := []struct {
		nome                     string
		qty, preco               int64
		desconto, urgencia       int64
		itens, desc, rush, total int64
	}{
		{"sem desconto nem urgencia", 2, 5000, 0, 0, 10000, 0, 0, 10000},
		{"só desconto", 2, 5000, 10, 0, 10000, 1000, 0, 9000},
		{"só urgência", 2, 5000, 0, 20, 10000, 0, 2000, 12000},
		{"os dois juntos", 2, 5000, 10, 20, 10000, 1000, 2000, 11000},
		// Os percentuais incidem sobre o subtotal, não um sobre o outro: 10% e
		// 20% de 100,00 são 10,00 e 20,00, e não 10,00 e 18,00.
		{"meio centavo arredonda para cima", 1, 333, 5, 0, 333, 17, 0, 316},
		{"cortesia de 100%", 1, 4000, 100, 0, 4000, 4000, 0, 0},
	}

	for _, c := range casos {
		pedido, err := s.CreateOrder(Order{
			ClientID:        cliente.ID,
			Date:            "2026-10-22",
			Status:          "Em produção",
			DiscountPercent: c.desconto,
			RushPercent:     c.urgencia,
			Items:           []OrderItem{{Name: "Bainha", Qty: c.qty, PriceCents: c.preco}},
		})
		if err != nil {
			t.Fatalf("%s: criando pedido: %v", c.nome, err)
		}
		if pedido.ItemsCents != c.itens {
			t.Errorf("%s: subtotal %d, esperava %d", c.nome, pedido.ItemsCents, c.itens)
		}
		if pedido.DiscountCents != c.desc {
			t.Errorf("%s: desconto %d, esperava %d", c.nome, pedido.DiscountCents, c.desc)
		}
		if pedido.RushCents != c.rush {
			t.Errorf("%s: urgência %d, esperava %d", c.nome, pedido.RushCents, c.rush)
		}
		if pedido.TotalCents != c.total {
			t.Errorf("%s: total %d, esperava %d", c.nome, pedido.TotalCents, c.total)
		}
	}
}

// TestFinanceiroContaOTotalComDesconto: o valor a receber é o que a cliente
// vai pagar. Antes do desconto existir, bastava somar os itens; agora, somar
// os itens prometeria ao ateliê um dinheiro que não vai entrar.
func TestFinanceiroContaOTotalComDesconto(t *testing.T) {
	s := bancoDeTeste(t)

	cliente, err := s.CreateClient(Client{Name: "Dona Delisa"})
	if err != nil {
		t.Fatalf("criando cliente: %v", err)
	}

	pedido, err := s.CreateOrder(Order{
		ClientID:        cliente.ID,
		Date:            "2026-10-22",
		Status:          "Em produção",
		DiscountPercent: 10,
		RushPercent:     20,
		Items:           []OrderItem{{Name: "Vestido", Qty: 1, PriceCents: 20000}},
	})
	if err != nil {
		t.Fatalf("criando pedido: %v", err)
	}

	sum, err := s.Summary()
	if err != nil {
		t.Fatalf("calculando o resumo: %v", err)
	}
	if sum.ReceivableCents != 22000 {
		t.Errorf("a receber %d, esperava 22000 (200,00 - 10%% + 20%%)", sum.ReceivableCents)
	}

	// Pago, o mesmo valor líquido vira faturamento. Quem paga o pedido é um
	// recebimento lançado, não um campo do formulário.
	if _, err := s.CreatePayment(Payment{
		OrderID: pedido.ID, Date: "2026-10-22", ValueCents: 22000, Method: "Pix",
	}); err != nil {
		t.Fatalf("dando baixa no pedido: %v", err)
	}
	sum, err = s.Summary()
	if err != nil {
		t.Fatalf("calculando o resumo de novo: %v", err)
	}
	if sum.RevenueCents != 22000 {
		t.Errorf("faturamento %d, esperava 22000", sum.RevenueCents)
	}
	if sum.ReceivableCents != 0 {
		t.Errorf("a receber %d, esperava 0", sum.ReceivableCents)
	}
}

// TestBackupPreservaDescontoEUrgencia: os percentuais ficam no pedido, e o
// backup é a única cópia dos dados do ateliê. Se eles não forem exportados, a
// restauração devolve todos os pedidos pelo valor cheio.
func TestBackupPreservaDescontoEUrgencia(t *testing.T) {
	s := bancoDeTeste(t)

	cliente, err := s.CreateClient(Client{Name: "Dona Delisa"})
	if err != nil {
		t.Fatalf("criando cliente: %v", err)
	}
	pedido, err := s.CreateOrder(Order{
		ClientID:        cliente.ID,
		Date:            "2026-10-22",
		Status:          "Pronto",
		DiscountPercent: 15,
		RushPercent:     25,
		Items:           []OrderItem{{Name: "Calça", Qty: 1, PriceCents: 10000}},
	})
	if err != nil {
		t.Fatalf("criando pedido: %v", err)
	}

	backup, err := s.Export()
	if err != nil {
		t.Fatalf("exportando: %v", err)
	}
	if err := s.Import(backup); err != nil {
		t.Fatalf("restaurando: %v", err)
	}

	restaurado, err := s.GetOrder(pedido.ID)
	if err != nil {
		t.Fatalf("relendo o pedido: %v", err)
	}
	if restaurado.DiscountPercent != 15 || restaurado.RushPercent != 25 {
		t.Errorf("percentuais vieram %d%% e %d%%, esperava 15%% e 25%%",
			restaurado.DiscountPercent, restaurado.RushPercent)
	}
	if restaurado.TotalCents != 11000 {
		t.Errorf("total restaurado %d, esperava 11000", restaurado.TotalCents)
	}
}

// TestPecaDoItemSobreviveAoCicloCompleto: a peça diz em qual roupa o serviço
// será feito. Como é texto do item, e não do pedido, some fácil num INSERT
// esquecido — e aí a ficha volta dizendo "bainha" sem dizer de quê.
func TestPecaDoItemSobreviveAoCicloCompleto(t *testing.T) {
	s := bancoDeTeste(t)

	cliente, err := s.CreateClient(Client{Name: "Dona Delisa"})
	if err != nil {
		t.Fatalf("criando cliente: %v", err)
	}

	pedido, err := s.CreateOrder(Order{
		ClientID: cliente.ID,
		Date:     "2026-10-22",
		Status:   "Em produção",
		Items: []OrderItem{
			{Name: "Bainha", Piece: "Calça jeans", Qty: 1, PriceCents: 2500},
			{Name: "Ajuste de cintura", Piece: "Calça jeans", Qty: 1, PriceCents: 3500},
			{Name: "Troca de zíper", Piece: "", Qty: 1, PriceCents: 3500},
		},
	})
	if err != nil {
		t.Fatalf("criando pedido: %v", err)
	}

	confere := func(momento string, o Order) {
		t.Helper()
		if len(o.Items) != 3 {
			t.Fatalf("%s: esperava 3 serviços, veio %d", momento, len(o.Items))
		}
		if o.Items[0].Piece != "Calça jeans" || o.Items[1].Piece != "Calça jeans" {
			t.Errorf("%s: peças vieram %q e %q", momento, o.Items[0].Piece, o.Items[1].Piece)
		}
		// Serviço sem peça informada continua válido, com o texto vazio.
		if o.Items[2].Piece != "" {
			t.Errorf("%s: o terceiro serviço deveria estar sem peça, veio %q", momento, o.Items[2].Piece)
		}
		// A ordem dos itens é a que ela montou na tela.
		if o.Items[0].Name != "Bainha" || o.Items[1].Name != "Ajuste de cintura" {
			t.Errorf("%s: a ordem dos serviços mudou: %+v", momento, o.Items)
		}
	}

	confere("ao criar", pedido)

	lido, err := s.GetOrder(pedido.ID)
	if err != nil {
		t.Fatalf("relendo: %v", err)
	}
	confere("ao reler", lido)

	lido.Items[2].Piece = "Vestido de festa"
	atualizado, err := s.UpdateOrder(lido.ID, lido)
	if err != nil {
		t.Fatalf("atualizando: %v", err)
	}
	if atualizado.Items[2].Piece != "Vestido de festa" {
		t.Errorf("depois de editar, a peça veio %q", atualizado.Items[2].Piece)
	}

	backup, err := s.Export()
	if err != nil {
		t.Fatalf("exportando: %v", err)
	}
	if err := s.Import(backup); err != nil {
		t.Fatalf("restaurando: %v", err)
	}
	restaurado, err := s.GetOrder(pedido.ID)
	if err != nil {
		t.Fatalf("relendo o restaurado: %v", err)
	}
	if restaurado.Items[0].Piece != "Calça jeans" || restaurado.Items[2].Piece != "Vestido de festa" {
		t.Errorf("o backup perdeu as peças: %+v", restaurado.Items)
	}
}

// TestEntregaPorPecaSobreviveAoCicloCompleto segue a data da peça e a baixa da
// retirada pelos mesmos caminhos em que elas podem se perder: a gravação, a
// releitura, a edição do pedido e o backup.
//
// O ponto perigoso é a edição: UpdateOrder apaga e reinsere todos os itens, e
// os três campos novos moram no item. Se a tela deixar de mandá-los de volta,
// ou se o INSERT esquecer uma coluna, a Maria abre o pedido para mudar um
// preço e perde, sem erro nenhum, a peça que a cliente já levou.
func TestEntregaPorPecaSobreviveAoCicloCompleto(t *testing.T) {
	s := bancoDeTeste(t)

	cliente, err := s.CreateClient(Client{Name: "Dona Delisa"})
	if err != nil {
		t.Fatalf("criando cliente: %v", err)
	}

	pedido, err := s.CreateOrder(Order{
		ClientID: cliente.ID,
		Date:     "2026-11-23",
		Due:      "2026-11-30",
		Status:   "Em produção",
		Items: []OrderItem{
			// A calça fica para sexta; o vestido segue a data do pedido.
			{Name: "Bainha", Piece: "Calça jeans", Qty: 1, PriceCents: 2500,
				Due: "2026-11-27", DueTime: "14:30"},
			{Name: "Ajuste de cintura", Piece: "Calça jeans", Qty: 1, PriceCents: 3500,
				Due: "2026-11-27", DueTime: "14:30"},
			{Name: "Troca de zíper", Piece: "Vestido", Qty: 1, PriceCents: 3000},
		},
	})
	if err != nil {
		t.Fatalf("criando pedido: %v", err)
	}

	confere := func(quando string, o Order) {
		t.Helper()
		if len(o.Items) != 3 {
			t.Fatalf("%s: esperava 3 itens, veio %d", quando, len(o.Items))
		}
		if o.Items[0].Due != "2026-11-27" || o.Items[0].DueTime != "14:30" {
			t.Errorf("%s: a bainha veio com entrega %q %q",
				quando, o.Items[0].Due, o.Items[0].DueTime)
		}
		if o.Items[1].Due != "2026-11-27" {
			t.Errorf("%s: o ajuste de cintura veio com entrega %q", quando, o.Items[1].Due)
		}
		// O vestido sem data própria segue o pedido, e é isso que o vazio diz.
		if o.Items[2].Due != "" || o.Items[2].DueTime != "" {
			t.Errorf("%s: o vestido devia seguir o pedido, veio %q %q",
				quando, o.Items[2].Due, o.Items[2].DueTime)
		}
	}
	confere("ao criar", pedido)

	lido, err := s.GetOrder(pedido.ID)
	if err != nil {
		t.Fatalf("relendo: %v", err)
	}
	confere("ao reler", lido)

	// A cliente passa na sexta e leva a calça. O vestido continua no ateliê.
	comCalcaEntregue, err := s.SetPieceDelivered(pedido.ID, "Calça jeans", "2026-11-27", "14:30", "2026-11-27")
	if err != nil {
		t.Fatalf("dando baixa na calça: %v", err)
	}
	if comCalcaEntregue.Items[0].DeliveredAt != "2026-11-27" ||
		comCalcaEntregue.Items[1].DeliveredAt != "2026-11-27" {
		t.Errorf("a baixa não pegou os dois serviços da calça: %+v", comCalcaEntregue.Items)
	}
	if comCalcaEntregue.Items[2].DeliveredAt != "" {
		t.Errorf("a baixa da calça levou o vestido junto: %q", comCalcaEntregue.Items[2].DeliveredAt)
	}

	// Editar o pedido não pode perder a retirada nem as datas das peças.
	paraEditar := comCalcaEntregue
	paraEditar.Items[2].PriceCents = 3200
	editado, err := s.UpdateOrder(paraEditar.ID, paraEditar)
	if err != nil {
		t.Fatalf("editando: %v", err)
	}
	confere("depois de editar", editado)
	if editado.Items[0].DeliveredAt != "2026-11-27" {
		t.Errorf("editar o pedido apagou a retirada da calça: %q", editado.Items[0].DeliveredAt)
	}
	if editado.Items[2].DeliveredAt != "" {
		t.Errorf("editar o pedido marcou o vestido como retirado: %q", editado.Items[2].DeliveredAt)
	}

	// Baixa registrada por engano tem volta.
	desmarcado, err := s.SetPieceDelivered(pedido.ID, "Calça jeans", "2026-11-27", "14:30", "")
	if err != nil {
		t.Fatalf("desmarcando a calça: %v", err)
	}
	if desmarcado.Items[0].DeliveredAt != "" || desmarcado.Items[1].DeliveredAt != "" {
		t.Errorf("a calça continuou marcada como retirada: %+v", desmarcado.Items)
	}

	// Peça que não existe no pedido é erro, e não uma baixa silenciosa em nada.
	if _, err := s.SetPieceDelivered(pedido.ID, "Paletó", "", "", "2026-11-27"); !errors.Is(err, ErrNotFound) {
		t.Errorf("peça inexistente devolveu %v, esperava ErrNotFound", err)
	}
	// Pedido que não existe é outro problema, e precisa dizer isso.
	if _, err := s.SetPieceDelivered(pedido.ID+999, "Calça jeans", "2026-11-27", "14:30", "2026-11-27"); !errors.Is(err, ErrNotFound) {
		t.Errorf("pedido inexistente devolveu %v, esperava ErrNotFound", err)
	}

	// O backup é o que ela exporta antes de mexer em produção: se ele perder a
	// retirada, a restauração traz de volta peças que já saíram do ateliê.
	if _, err := s.SetPieceDelivered(pedido.ID, "Calça jeans", "2026-11-27", "14:30", "2026-11-27"); err != nil {
		t.Fatalf("remarcando a calça: %v", err)
	}
	backup, err := s.Export()
	if err != nil {
		t.Fatalf("exportando: %v", err)
	}
	if err := s.Import(backup); err != nil {
		t.Fatalf("restaurando: %v", err)
	}
	restaurado, err := s.GetOrder(pedido.ID)
	if err != nil {
		t.Fatalf("relendo o restaurado: %v", err)
	}
	confere("depois do backup", restaurado)
	if restaurado.Items[0].DeliveredAt != "2026-11-27" {
		t.Errorf("o backup perdeu a retirada da calça: %+v", restaurado.Items)
	}
}

// Duas peças sem nome, com datas diferentes: é o pedido que a Maria faz
// quando não escreve o nome da peça, e foi o que escondeu uma entrega da
// agenda. A data da peça que sai antes tem de chegar inteira ao banco, e a
// baixa da retirada tem de pegar só a peça que a cliente levou — pelo nome,
// que é vazio nas duas, as duas sairiam juntas.
func TestRetiradaDeDuasPecasSemNomeNaoSeConfundem(t *testing.T) {
	s := bancoDeTeste(t)

	cliente, err := s.CreateClient(Client{Name: "Dona Delisa"})
	if err != nil {
		t.Fatalf("criando cliente: %v", err)
	}

	pedido, err := s.CreateOrder(Order{
		ClientID: cliente.ID,
		Date:     "2026-11-23",
		Due:      "2026-11-30",
		Status:   "Em produção",
		Items: []OrderItem{
			// A primeira peça fica para o dia do pedido; a segunda precisa
			// sair antes, e é essa data que desaparecia.
			{Name: "Bainha", Qty: 1, PriceCents: 2500},
			{Name: "Troca de zíper", Qty: 1, PriceCents: 3500,
				Due: "2026-11-25", DueTime: "10:00"},
		},
	})
	if err != nil {
		t.Fatalf("criando pedido: %v", err)
	}

	lido, err := s.GetOrder(pedido.ID)
	if err != nil {
		t.Fatalf("relendo: %v", err)
	}
	if lido.Items[0].Due != "" {
		t.Errorf("a primeira peça devia seguir o pedido, veio %q", lido.Items[0].Due)
	}
	if lido.Items[1].Due != "2026-11-25" || lido.Items[1].DueTime != "10:00" {
		t.Errorf("a peça que sai antes veio com entrega %q %q",
			lido.Items[1].Due, lido.Items[1].DueTime)
	}

	// A cliente passa no dia 25 e leva só o zíper.
	comZiperEntregue, err := s.SetPieceDelivered(pedido.ID, "", "2026-11-25", "10:00", "2026-11-25")
	if err != nil {
		t.Fatalf("dando baixa no zíper: %v", err)
	}
	if comZiperEntregue.Items[1].DeliveredAt != "2026-11-25" {
		t.Errorf("a baixa não pegou o zíper: %q", comZiperEntregue.Items[1].DeliveredAt)
	}
	if comZiperEntregue.Items[0].DeliveredAt != "" {
		t.Errorf("a baixa do zíper levou a bainha junto: %q", comZiperEntregue.Items[0].DeliveredAt)
	}

	// E a peça sem data própria tem o seu próprio endereço: a data vazia.
	comTudoEntregue, err := s.SetPieceDelivered(pedido.ID, "", "", "", "2026-11-30")
	if err != nil {
		t.Fatalf("dando baixa na bainha: %v", err)
	}
	if comTudoEntregue.Items[0].DeliveredAt != "2026-11-30" {
		t.Errorf("a baixa não pegou a bainha: %q", comTudoEntregue.Items[0].DeliveredAt)
	}
	if comTudoEntregue.Items[1].DeliveredAt != "2026-11-25" {
		t.Errorf("a baixa da bainha mudou o dia em que o zíper saiu: %q",
			comTudoEntregue.Items[1].DeliveredAt)
	}
}
