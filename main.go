package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/boltdb/bolt"
)

// Transaction struct
type Transaction struct {
	ID        string  `json:"id"`
	From      string  `json:"from"`
	To        string  `json:"to"`
	Amount    float64 `json:"amount"`
	Data      string  `json:"data"` // e.g., patient record
	Timestamp int64   `json:"timestamp"`
}

// Block struct
type Block struct {
	Timestamp    int64
	Transactions []Transaction
	PrevHash     string
	Hash         string
	Nonce        int
	MerkleRoot   string
}

// CalculateMerkleRoot
func CalculateMerkleRoot(transactions []Transaction) string {
	if len(transactions) == 0 {
		return ""
	}
	var hashes []string
	for _, tx := range transactions {
		txBytes, _ := json.Marshal(tx)
		hash := sha256.Sum256(txBytes)
		hashes = append(hashes, hex.EncodeToString(hash[:]))
	}
	for len(hashes) > 1 {
		var newHashes []string
		for i := 0; i < len(hashes); i += 2 {
			if i+1 < len(hashes) {
				combined := hashes[i] + hashes[i+1]
				hash := sha256.Sum256([]byte(combined))
				newHashes = append(newHashes, hex.EncodeToString(hash[:]))
			} else {
				newHashes = append(newHashes, hashes[i])
			}
		}
		hashes = newHashes
	}
	return hashes[0]
}

// CalculateHash
func (b *Block) CalculateHash() string {
	record := strconv.Itoa(int(b.Timestamp)) + b.PrevHash + strconv.Itoa(b.Nonce) + b.MerkleRoot
	h := sha256.New()
	h.Write([]byte(record))
	hashed := h.Sum(nil)
	return hex.EncodeToString(hashed)
}

// MineBlock (PoW sederhana: hash mulai dengan "000")
func (b *Block) MineBlock(difficulty int) {
	target := strings.Repeat("0", difficulty)
	for {
		hash := b.CalculateHash()
		if strings.HasPrefix(hash, target) {
			b.Hash = hash
			break
		}
		b.Nonce++
	}
}

// NewBlock
func NewBlock(transactions []Transaction, prevHash string) *Block {
	block := &Block{
		Timestamp:    time.Now().Unix(),
		Transactions: transactions,
		PrevHash:     prevHash,
		Hash:         "",
		Nonce:        0,
		MerkleRoot:   CalculateMerkleRoot(transactions),
	}
	block.MineBlock(3) // Difficulty 3
	return block
}

// Blockchain struct
type Blockchain struct {
	blocks              []*Block
	pendingTransactions []Transaction
	db                  *bolt.DB
	balances            map[string]float64
}

// NewBlockchain
func NewBlockchain() *Blockchain {
	db, err := bolt.Open("blockchain.db", 0600, nil)
	if err != nil {
		log.Fatal(err)
	}
	err = db.Update(func(tx *bolt.Tx) error {
		_, err := tx.CreateBucketIfNotExists([]byte("blocks"))
		if err != nil {
			return err
		}
		_, err = tx.CreateBucketIfNotExists([]byte("balances"))
		return err
	})
	if err != nil {
		log.Fatal(err)
	}
	genesisTx := Transaction{ID: "genesis", From: "", To: "miner", Amount: 50, Data: "Genesis Block", Timestamp: time.Now().Unix()}
	genesis := NewBlock([]Transaction{genesisTx}, "")
	bc := &Blockchain{
		blocks:              []*Block{genesis},
		pendingTransactions: []Transaction{},
		db:                  db,
		balances:            make(map[string]float64),
	}
	bc.balances["miner"] = 50
	bc.saveBlock(genesis)
	bc.saveBalances()
	return bc
}

// saveBlock
func (bc *Blockchain) saveBlock(block *Block) {
	bc.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket([]byte("blocks"))
		blockBytes, _ := json.Marshal(block)
		return b.Put(fmt.Appendf(nil, "%d", len(bc.blocks)-1), blockBytes)
	})
}

// saveBalances
func (bc *Blockchain) saveBalances() {
	bc.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket([]byte("balances"))
		for addr, bal := range bc.balances {
			b.Put([]byte(addr), fmt.Appendf(nil, "%.2f", bal))
		}
		return nil
	})
}

// AddBlock
func (bc *Blockchain) AddBlock(miner string) {
	if len(bc.pendingTransactions) == 0 {
		return
	}
	// Add mining reward
	rewardTx := Transaction{ID: fmt.Sprintf("reward-%d", time.Now().Unix()), From: "", To: miner, Amount: 10, Data: "Mining Reward", Timestamp: time.Now().Unix()}
	bc.pendingTransactions = append(bc.pendingTransactions, rewardTx)
	prevBlock := bc.blocks[len(bc.blocks)-1]
	newBlock := NewBlock(bc.pendingTransactions, prevBlock.Hash)
	bc.blocks = append(bc.blocks, newBlock)
	bc.saveBlock(newBlock)
	// Update balances
	for _, tx := range bc.pendingTransactions {
		if tx.From != "" {
			bc.balances[tx.From] -= tx.Amount
		}
		bc.balances[tx.To] += tx.Amount
	}
	bc.saveBalances()
	bc.pendingTransactions = []Transaction{}
}

// AddTransaction
func (bc *Blockchain) AddTransaction(tx Transaction) error {
	if tx.From != "" && bc.balances[tx.From] < tx.Amount {
		return fmt.Errorf("insufficient balance")
	}
	bc.pendingTransactions = append(bc.pendingTransactions, tx)
	return nil
}

// IsValid memeriksa integritas blockchain
func (bc *Blockchain) IsValid() bool {
	for i := 1; i < len(bc.blocks); i++ {
		current := bc.blocks[i]
		prev := bc.blocks[i-1]
		if current.Hash != current.CalculateHash() {
			return false
		}
		if current.PrevHash != prev.Hash {
			return false
		}
		if current.MerkleRoot != CalculateMerkleRoot(current.Transactions) {
			return false
		}
	}
	return true
}

// Print
func (bc *Blockchain) Print() {
	for i, block := range bc.blocks {
		fmt.Printf("Block %d:\n", i)
		fmt.Printf("Timestamp: %d\n", block.Timestamp)
		fmt.Printf("Merkle Root: %s\n", block.MerkleRoot)
		fmt.Printf("Prev Hash: %s\n", block.PrevHash)
		fmt.Printf("Hash: %s\n", block.Hash)
		fmt.Printf("Nonce: %d\n", block.Nonce)
		for _, tx := range block.Transactions {
			fmt.Printf("  Tx ID: %s, From: %s, To: %s, Amount: %.2f, Data: %s\n", tx.ID, tx.From, tx.To, tx.Amount, tx.Data)
		}
		fmt.Println()
	}
}

// API Handlers
func handleGetBlocks(w http.ResponseWriter, r *http.Request, bc *Blockchain) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(bc.blocks)
}

func handleGetBalance(w http.ResponseWriter, r *http.Request, bc *Blockchain) {
	addr := strings.TrimPrefix(r.URL.Path, "/balance/")
	bal, exists := bc.balances[addr]
	if !exists {
		bal = 0
	}
	json.NewEncoder(w).Encode(map[string]float64{addr: bal})
}

func handleAddTransaction(w http.ResponseWriter, r *http.Request, bc *Blockchain) {
	var tx Transaction
	json.NewDecoder(r.Body).Decode(&tx)
	tx.Timestamp = time.Now().Unix()
	err := bc.AddTransaction(tx)
	if err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	w.WriteHeader(200)
}

func handleMineBlock(w http.ResponseWriter, r *http.Request, bc *Blockchain) {
	miner := r.URL.Query().Get("miner")
	if miner == "" {
		miner = "miner"
	}
	bc.AddBlock(miner)
	w.WriteHeader(200)
}

func main() {
	bc := NewBlockchain()
	defer bc.db.Close()

	// Start API server in goroutine
	go func() {
		http.HandleFunc("/blocks", func(w http.ResponseWriter, r *http.Request) { handleGetBlocks(w, r, bc) })
		http.HandleFunc("/balance/", func(w http.ResponseWriter, r *http.Request) { handleGetBalance(w, r, bc) })
		http.HandleFunc("/transaction", func(w http.ResponseWriter, r *http.Request) { handleAddTransaction(w, r, bc) })
		http.HandleFunc("/mine", func(w http.ResponseWriter, r *http.Request) { handleMineBlock(w, r, bc) })
		fmt.Println("API server running on :8080")
		log.Fatal(http.ListenAndServe(":8080", nil))
	}()

	// Demo transactions
	err := bc.AddTransaction(Transaction{ID: "tx1", From: "miner", To: "Alice", Amount: 10, Data: "Transfer", Timestamp: time.Now().Unix()})
	if err != nil {
		fmt.Println(err)
	}
	bc.AddBlock("miner")
	err = bc.AddTransaction(Transaction{ID: "tx2", From: "Alice", To: "Bob", Amount: 5, Data: "Transfer", Timestamp: time.Now().Unix()})
	if err != nil {
		fmt.Println(err)
	}
	bc.AddBlock("miner")

	fmt.Println("Blockchain:")
	bc.Print()
	fmt.Printf("Balances:\n")
	for addr, bal := range bc.balances {
		fmt.Printf("%s: %.2f\n", addr, bal)
	}
	fmt.Printf("Blockchain valid: %t\n", bc.IsValid())

	// Keep running
	select {}
}
