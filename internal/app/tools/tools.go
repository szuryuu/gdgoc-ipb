// Package tools membungkus tool agen. Slice 3a hanya berisi tool BACA: model memilih sendiri
// yang mana dipanggil lewat function calling, dan tidak pernah diberi tool tulis (confirm, offer, dispute, upload).
package tools

import (
	"context"
	"fmt"
	"mime"
	"path"
	"strings"

	"google.golang.org/genai"

	"saksiretur/internal/app/orders"
	"saksiretur/internal/app/returns"
	"saksiretur/internal/app/rules"
)

// Result adalah keluaran satu tool: ringkasan teks untuk model, plus (untuk gambar) media yang ikut dikirim.
type Result struct {
	Text          string
	Parts         []*genai.FunctionResponsePart
	EvidenceLabel string // neutral label successfully opened by this tool
	Observed      bool   // media was actually attached to the model request
}

// Tool adalah satu tool baca yang boleh dipanggil model.
type Tool struct {
	Name        string        // nama yang dipanggil model, mis. "returns.get_return_detail"
	Label       string        // label trace untuk seller, mis. "Ambil detail retur"
	Description string        // petunjuk untuk model, dipakai memilih tool
	Parameters  *genai.Schema // skema argumen (OpenAPI 3.0)
	Call        func(ctx context.Context, args map[string]any) (Result, error)
}

// CaseData adalah data kasus yang sudah diambil orkestrator sebelum model bekerja; tool-tool dibangun
// terikat pada satu kasus supaya model tidak bisa membaca data kasus lain.
type CaseData struct {
	Detail        returns.ReturnDetail
	Order         orders.Order
	Evidence      map[string][]byte      // label bukti netral -> isi
	EvidenceMIME  map[string]string      // label bukti netral -> MIME
	BuyerEvidence []returns.EvidenceFile // names are neutral labels
	PackingVideo  string                 // neutral label
	// OpenVideo uploads an already-fetched buyer/seller video to the model file service.
	// It stays in the agent layer so this package remains read-only and provider-neutral.
	OpenVideo func(ctx context.Context, name string) (Result, error)
}

// ForCase membangun daftar tool baca untuk satu kasus. Daftarnya TIDAK pernah memuat tool tulis;
// test memeriksanya (TestForCaseReadOnly).
func ForCase(d CaseData) []Tool {
	obj := func(props map[string]*genai.Schema, required ...string) *genai.Schema {
		return &genai.Schema{Type: genai.TypeObject, Properties: props, Required: required}
	}
	str := &genai.Schema{Type: genai.TypeString}

	evidenceOf := func(args map[string]any) (returns.EvidenceFile, []byte, error) {
		name, _ := args["name"].(string)
		name = normalizeEvidenceLabel(name)
		for _, f := range d.BuyerEvidence {
			if normalizeEvidenceLabel(f.Name) == name {
				return f, d.Evidence[f.Name], nil
			}
		}
		return returns.EvidenceFile{}, nil, fmt.Errorf("label bukti pembeli tidak dikenal")
	}
	labels := make([]string, 0, len(d.BuyerEvidence))
	for _, f := range d.BuyerEvidence {
		labels = append(labels, f.Name)
	}
	openBuyerDescription := "Buka satu bukti pembeli untuk dilihat isinya, termasuk video unboxing bila tersedia."
	if len(labels) > 0 {
		openBuyerDescription += " Gunakan salah satu label netral persis berikut: " + strings.Join(labels, ", ") + "."
	} else {
		openBuyerDescription += " Tidak ada label bukti pembeli yang tersedia."
	}

	// Data inti kasus dikembalikan dari memori (orkestrator mengambilnya dari marketplace sebelum loop);
	// model tetap memutuskan sendiri tool mana yang dipanggil.
	return []Tool{
		{
			Name:        "returns.get_return_detail",
			Label:       "Ambil detail retur",
			Description: "Detail pengajuan retur dari marketplace: alasan pembeli, barang, nominal refund, dan tenggat.",
			Parameters:  obj(nil),
			Call: func(ctx context.Context, args map[string]any) (Result, error) {
				r := d.Detail
				return Result{Text: fmt.Sprintf("return_sn %s, alasan %s, teks pembeli %q, barang %s (%s), nominal %s, status %s.",
					r.ReturnSN, r.Reason, r.TextReason, itemName(r), rules.FormatRupiah(itemPrice(r)), rules.FormatRupiah(r.RefundAmount), r.Status)}, nil
			},
		},
		{
			Name:        "orders.get_order_detail",
			Label:       "Ambil data pesanan",
			Description: "Detail pesanan asal dari marketplace: barang, jumlah, harga, ongkir, dan waktu kirim.",
			Parameters:  obj(nil),
			Call: func(ctx context.Context, args map[string]any) (Result, error) {
				o := d.Order
				items := 0
				for _, it := range o.ItemList {
					items += it.ModelQuantityPurchased
				}
				return Result{Text: fmt.Sprintf("order_sn %s, %d barang, total %s, ongkir %s, dikirim (unix) %d.",
					o.OrderSN, items, rules.FormatRupiah(o.TotalAmount), rules.FormatRupiah(o.ActualShippingFee), o.ShipTime)}, nil
			},
		},
		{
			Name:        "evidence.list_buyer_evidence",
			Label:       "Ambil daftar bukti pembeli",
			Description: "Daftar berkas bukti yang dilampirkan pembeli pada retur ini.",
			Parameters:  obj(nil),
			Call: func(ctx context.Context, args map[string]any) (Result, error) {
				list := ""
				for i, f := range d.BuyerEvidence {
					list += fmt.Sprintf("%d. %s (%s)\n", i+1, f.Name, f.Type)
				}
				if list == "" {
					list = "Pembeli tidak melampirkan berkas bukti."
				}
				return Result{Text: list}, nil
			},
		},
		{
			Name:        "evidence.open_buyer_evidence",
			Label:       "Lihat video unboxing pembeli",
			Description: openBuyerDescription,
			Parameters:  obj(map[string]*genai.Schema{"name": str}, "name"),
			Call: func(ctx context.Context, args map[string]any) (Result, error) {
				f, data, err := evidenceOf(args)
				if err != nil {
					return Result{}, err
				}
				if f.Type == "video" {
					if d.OpenVideo == nil {
						return Result{}, fmt.Errorf("video unboxing pembeli tidak tersedia untuk diperiksa")
					}
					result, err := d.OpenVideo(ctx, f.Name)
					if err != nil {
						return Result{}, err
					}
					result.EvidenceLabel, result.Observed = f.Name, true
					return result, nil
				}
				if f.Type != "image" {
					return Result{}, fmt.Errorf("jenis bukti %s tidak didukung", f.Type)
				}
				if len(data) == 0 {
					return Result{}, fmt.Errorf("isi berkas %s tidak bisa diambil", f.Name)
				}
				mediaType := d.EvidenceMIME[f.Name]
				if mediaType == "" {
					mediaType = mime.TypeByExtension(path.Ext(f.Name))
				}
				if mediaType == "" {
					mediaType = "image/jpeg"
				}
				part := genai.NewFunctionResponsePartFromBytes(data, mediaType)
				return Result{Text: "Gambar bukti pembeli dibuka.", Parts: []*genai.FunctionResponsePart{part}, EvidenceLabel: f.Name, Observed: true}, nil
			},
		},
		{
			Name:        "evidence.open_packing_video",
			Label:       "Lihat video packing",
			Description: "Lihat video packing kamu bila tersedia.",
			Parameters:  obj(nil),
			Call: func(ctx context.Context, args map[string]any) (Result, error) {
				if d.PackingVideo == "" || d.OpenVideo == nil {
					return Result{Text: "Video packing belum tersedia."}, nil
				}
				result, err := d.OpenVideo(ctx, d.PackingVideo)
				if err != nil {
					return Result{}, err
				}
				result.EvidenceLabel, result.Observed = d.PackingVideo, true
				return result, nil
			},
		},
	}
}

func normalizeEvidenceLabel(name string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	for {
		before := name
		for _, prefix := range []string{"- ", "* ", "• ", "– ", "— "} {
			if strings.HasPrefix(name, prefix) {
				name = strings.TrimSpace(strings.TrimPrefix(name, prefix))
				break
			}
		}
		digits := 0
		for digits < len(name) && name[digits] >= '0' && name[digits] <= '9' {
			digits++
		}
		if digits > 0 && digits < len(name) {
			switch name[digits] {
			case '.', ')', ':':
				name = strings.TrimSpace(name[digits+1:])
			case '-':
				name = strings.TrimSpace(name[digits+1:])
			}
		}
		if open := strings.Index(name, " ("); open > 0 {
			name = strings.TrimSpace(name[:open])
		}
		if name == before {
			return name
		}
	}
}

func itemName(d returns.ReturnDetail) string {
	if len(d.Item) == 0 {
		return "(tidak diketahui)"
	}
	return d.Item[0].Name
}

func itemPrice(d returns.ReturnDetail) int64 {
	if len(d.Item) == 0 {
		return d.RefundAmount
	}
	return d.Item[0].ItemPrice
}
