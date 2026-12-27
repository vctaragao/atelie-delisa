package store

// Todos os valores monetários trafegam como centavos (int64). Isso evita os
// erros de arredondamento que float64 introduz ao somar preços.

type Client struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Phone      string `json:"phone"`
	Address    string `json:"address"`
	Notes      string `json:"notes"`
	OrderCount int    `json:"orderCount"`
}

type Service struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Category   string `json:"category"`
	PriceCents int64  `json:"priceCents"`
	Time       string `json:"time"`
}

// OrderItem é um serviço dentro do pedido. Piece é a peça de roupa em que ele
// será feito — "calça jeans", "vestido de festa" —, texto livre e opcional.
//
// Due, DueTime e DeliveredAt são da peça, não do serviço: a tela grava os três
// iguais em todos os serviços do mesmo bloco de peça. Due vazio significa que
// a peça segue a data do pedido, e DeliveredAt vazio que ela ainda não foi
// retirada.
type OrderItem struct {
	ID          int64  `json:"id"`
	ServiceID   *int64 `json:"serviceId"`
	Name        string `json:"name"`
	Piece       string `json:"piece"`
	Qty         int64  `json:"qty"`
	PriceCents  int64  `json:"priceCents"`
	Due         string `json:"due"`
	DueTime     string `json:"dueTime"`
	DeliveredAt string `json:"deliveredAt"`
}

// Payment é um dinheiro que entrou num pedido. A cliente deixa a peça e paga
// um sinal, volta na entrega e paga o resto: cada um desses recebimentos é um
// Payment, e a soma deles é o que o pedido tem de pago.
//
// ValueCents é o que a cliente pagou. Quando o pagamento foi na maquininha,
// não é o que entra na conta do ateliê: ver FeeCents e NetCents.
type Payment struct {
	ID         int64  `json:"id"`
	OrderID    int64  `json:"orderId"`
	Date       string `json:"date"`
	ValueCents int64  `json:"valueCents"`
	Method     string `json:"method"`
	Notes      string `json:"notes"`

	// Installments é em quantas vezes a cliente parcelou. Vale 1 em tudo que
	// não é crédito parcelado, porque a taxa da maquininha é cobrada por
	// número de parcelas e o à vista é o 1x da tabela.
	Installments int `json:"installments"`

	// NetOverrideCents é o que caiu de verdade na conta, copiado do extrato,
	// quando o extrato vier diferente da conta da taxa cadastrada.
	//
	// Nulo e zero querem dizer coisas diferentes: nulo é "não corrigi, use a
	// taxa cadastrada"; zero seria uma baixa em que não entrou nada. Por isso
	// é um ponteiro, e não um int64 que trataria os dois casos como o mesmo.
	NetOverrideCents *int64 `json:"netOverrideCents"`

	// FeeCents e NetCents só saem do banco: são a taxa já resolvida pela view
	// payment_net — a correção manual, se houver, e senão a taxa cadastrada
	// para a forma e as parcelas. Mandá-los numa baixa não muda nada.
	FeeCents int64 `json:"feeCents"`
	NetCents int64 `json:"netCents"`
}

// CardFee é a taxa que a maquininha desconta de uma forma de pagamento.
//
// PercentBp está em centésimos de por cento: 3,15% é 315. Inteiro pelo mesmo
// motivo que o dinheiro está em centavos — porcentagem em ponto flutuante
// acumula erro, e aqui ela multiplica todo o faturamento do mês.
//
// Uma linha por forma e por número de parcelas. Forma sem linha nenhuma não
// tem taxa, que é o caso do Pix e do dinheiro.
type CardFee struct {
	Method       string `json:"method"`
	Installments int    `json:"installments"`
	PercentBp    int    `json:"percentBp"`
}

// Order traz o pedido com a conta já fechada. Os percentuais são o que a
// Maria combina com a cliente; os valores em centavos são derivados deles
// pela view order_totals, e por isso só saem do banco — mandá-los numa
// alteração não muda nada.
//
// Paid, PaidCents, BalanceCents e Payments também só saem do banco: quem paga
// o pedido são as linhas de order_payments, criadas uma a uma. Mandar paid
// numa alteração do pedido não dá baixa em nada.
type Order struct {
	ID              int64       `json:"id"`
	Number          string      `json:"number"`
	ClientID        int64       `json:"clientId"`
	ClientName      string      `json:"clientName"`
	Date            string      `json:"date"`
	Due             string      `json:"due"`
	DueTime         string      `json:"dueTime"`
	Status          string      `json:"status"`
	Payment         string      `json:"payment"`
	Paid            bool        `json:"paid"`
	Notes           string      `json:"notes"`
	DiscountPercent int64       `json:"discountPercent"`
	RushPercent     int64       `json:"rushPercent"`
	Items           []OrderItem `json:"items"`
	ItemsCents      int64       `json:"itemsCents"`
	DiscountCents   int64       `json:"discountCents"`
	RushCents       int64       `json:"rushCents"`
	TotalCents      int64       `json:"totalCents"`
	Payments        []Payment   `json:"payments"`
	PaidCents       int64       `json:"paidCents"`
	BalanceCents    int64       `json:"balanceCents"`

	// O que a maquininha levou das baixas deste pedido, e o que sobrou. O
	// saldo do pedido continua saindo de PaidCents, e não daqui: quem pagou
	// R$ 100 no cartão quitou R$ 100 do pedido, mesmo que só R$ 96 tenham
	// entrado na conta. A taxa é custo do ateliê, não dívida da cliente.
	FeeCents int64 `json:"feeCents"`
	NetCents int64 `json:"netCents"`

	// PayLaterAt é o dia em que ficou combinado que a cliente paga depois —
	// ela levou a peça devendo, e isso foi conferido, não esquecido. Vazio
	// com a peça já fora do ateliê é o que põe o pedido na lista de
	// conferência: pode ser uma baixa que ninguém lançou.
	//
	// Como Paid e Payments, só sai do banco: quem mexe nisso é a rota
	// PUT /api/orders/{id}/pay-later, e mandá-la numa alteração do pedido não
	// combina nada.
	PayLaterAt string `json:"payLaterAt"`
}

type Transaction struct {
	ID          int64  `json:"id"`
	Date        string `json:"date"`
	Type        string `json:"type"`
	Description string `json:"description"`
	ValueCents  int64  `json:"valueCents"`
	Payment     string `json:"payment"`
}

// Summary alimenta o Dashboard e a página Financeiro numa única chamada.
type Summary struct {
	RevenueCents    int64   `json:"revenueCents"`
	ReceivableCents int64   `json:"receivableCents"`
	ExpenseCents    int64   `json:"expenseCents"`
	BalanceCents    int64   `json:"balanceCents"`
	InProgress      int     `json:"inProgress"`
	Ready           int     `json:"ready"`
	RecentOrders    []Order `json:"recentOrders"`
	UpcomingOrders  []Order `json:"upcomingOrders"`
}

// Backup é o formato de exportação/importação em JSON.
//
// Messages e CardFees chegaram depois e podem faltar num arquivo antigo:
// nesse caso a restauração deixa as mensagens e as taxas atuais como estão,
// em vez de apagá-las.
type Backup struct {
	Version      int               `json:"version"`
	ExportedAt   string            `json:"exportedAt"`
	Clients      []Client          `json:"clients"`
	Services     []Service         `json:"services"`
	Orders       []Order           `json:"orders"`
	Transactions []Transaction     `json:"transactions"`
	Messages     []MessageTemplate `json:"messages"`
	CardFees     []CardFee         `json:"cardFees"`
}

// OrderStatuses são os únicos status aceitos, na ordem em que aparecem na UI.
var OrderStatuses = []string{
	"Orçamento", "Aguardando", "Em produção", "Pronto", "Entregue", "Cancelado",
}

func ValidStatus(s string) bool {
	for _, v := range OrderStatuses {
		if v == s {
			return true
		}
	}
	return false
}

// ---------- relatório do período ----------

// ReportService é uma linha do "serviços mais pedidos". O valor é o dos itens
// (quantidade × preço), antes do desconto e da urgência, que são do pedido
// inteiro e não de um serviço específico.
type ReportService struct {
	Name       string `json:"name"`
	Qty        int64  `json:"qty"`
	Orders     int    `json:"orders"`
	TotalCents int64  `json:"totalCents"`
}

// ReportClient é uma linha do "clientes que mais gastaram", já com desconto e
// urgência aplicados — é o que a cliente pagou ou vai pagar.
type ReportClient struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Orders     int    `json:"orders"`
	TotalCents int64  `json:"totalCents"`
}

type ReportStatus struct {
	Status string `json:"status"`
	Orders int    `json:"orders"`
}

// Report é o fechamento de um período, da data inicial à final, inclusive.
//
// Um pedido entra no período pela sua data de entrada. Pedidos cancelados
// ficam fora de todos os valores — só aparecem na contagem por status.
type Report struct {
	From string `json:"from"`
	To   string `json:"to"`

	Orders        int   `json:"orders"`
	Pieces        int64 `json:"pieces"`
	ClientsServed int   `json:"clientsServed"`

	OrdersCents     int64 `json:"ordersCents"`     // valor dos pedidos do período
	AverageCents    int64 `json:"averageCents"`    // valor médio por pedido
	PaidCents       int64 `json:"paidCents"`       // o que já foi pago
	ReceivableCents int64 `json:"receivableCents"` // o que falta receber
	DiscountCents   int64 `json:"discountCents"`   // desconto concedido
	RushCents       int64 `json:"rushCents"`       // acréscimo de urgência

	IncomeCents  int64 `json:"incomeCents"`  // entradas lançadas no financeiro
	ExpenseCents int64 `json:"expenseCents"` // saídas lançadas no financeiro
	ResultCents  int64 `json:"resultCents"`  // pago + entradas − saídas

	// A parte da maquininha e o resultado depois dela. ResultCents continua
	// sendo a conta pelo valor cheio, de propósito: as duas linhas lado a lado
	// é que mostram o tamanho da taxa no mês. Num período sem cartão nenhum,
	// CardFeeCents é zero e os dois resultados são iguais.
	CardFeeCents   int64 `json:"cardFeeCents"`   // o que a maquininha descontou
	NetPaidCents   int64 `json:"netPaidCents"`   // o que foi pago, já sem a taxa
	NetResultCents int64 `json:"netResultCents"` // pago líquido + entradas − saídas

	TopServices []ReportService `json:"topServices"`
	TopClients  []ReportClient  `json:"topClients"`
	ByStatus    []ReportStatus  `json:"byStatus"`
}

// MessageTemplate é uma mensagem pronta do WhatsApp, escrita pela Maria.
//
// Body aceita apelidos entre chaves — {cliente}, {pedido}, {servicos},
// {total}, {entrega} — trocados pelos dados do pedido na hora de abrir a
// conversa. SuggestStatus liga a mensagem a uma situação do pedido: vazio
// significa que ela não é escolhida sozinha.
type MessageTemplate struct {
	ID            int64  `json:"id"`
	Name          string `json:"name"`
	Body          string `json:"body"`
	SuggestStatus string `json:"suggestStatus"`
	Position      int64  `json:"position"`
}
