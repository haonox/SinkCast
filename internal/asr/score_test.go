package asr_test

import (
	"strings"
	"testing"
	"unicode"
)

type utterance struct {
	clip, reference string
	terms           []string
}

// Fixed references, chosen before running any of the candidate models.
var corpus = []utterance{
	{"interview/intro", "你好请先简单介绍一下自己", nil},
	{"interview/question", "我想问一下你是如何解决这个问题的", nil},
	{"interview/why", "为什么", nil},
	{"interview/how", "怎么实现的", nil},
	{"interview/more", "还有呢", nil},
	{"interview/end", "好的今天的面试就到这里谢谢你", nil},
	{"technical/load", "如果数据库的负载并不高你会如何排查性能问题", []string{"数据库", "负载", "性能"}},
	{"technical/cache", "你能解释一下缓存击穿和缓存穿透的区别吗", []string{"缓存击穿", "缓存穿透"}},
	{"technical/index", "在什么情况下联合索引会失效", []string{"联合索引"}},
	{"technical/lock", "请说说分布式锁的实现方式以及如何避免死锁", []string{"分布式锁", "死锁"}},
	{"technical/order", "在高并发的情况下你们是如何解决库存超卖问题的", []string{"高并发", "库存超卖"}},
	{"technical/tx", "事务隔离级别和脏读有什么关系", []string{"事务隔离级别", "脏读"}},
	{"technical/go", "在Go语言中如何判断一个Channel已经关闭了", []string{"Go", "Channel"}},
	{"technical/cpu", "如果CPU使用率突然升高你会优先检查什么", []string{"CPU"}},
	{"technical/tcp", "为什么TCP建立连接需要三次握手", []string{"TCP", "三次握手"}},
	{"technical/queue", "你们用Kafka的时候如何避免消息重复消费", []string{"Kafka", "重复消费"}},
	{"technical/docker", "你能介绍一下Docker镜像和容器的区别吗", []string{"Docker", "镜像", "容器"}},
	{"technical/sql", "你是如何定位并优化慢SQL查询的", []string{"SQL"}},
}

func normalize(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsPunct(r) || unicode.IsSpace(r) {
			return -1
		}
		return unicode.ToLower(r)
	}, text)
}

// Do not count "Go" in "Google" or "SQL" in "MySQL". English acronyms
// spelled out with spaces have already been joined by normalize.
func containsTerm(text, term string) bool {
	if term == "" {
		return false
	}
	if term[0] >= 'a' && term[0] <= 'z' {
		for _, word := range strings.FieldsFunc(text, func(r rune) bool { return !unicode.Is(unicode.Latin, r) }) {
			if word == term {
				return true
			}
		}
		return false
	}
	return strings.Contains(text, term)
}

// Levenshtein distance in characters, including each letter of English terms.
func distance(want, got []rune) int {
	row := make([]int, len(got)+1)
	for j := range row {
		row[j] = j
	}
	for i, x := range want {
		prev := row[0]
		row[0] = i + 1
		for j, y := range got {
			cost := prev
			if x != y {
				cost++
			}
			prev, row[j+1] = row[j+1], min(cost, row[j]+1, row[j+1]+1)
		}
	}
	return row[len(got)]
}

type score struct {
	errors, chars, hits, terms, exact, total int
}

func (s *score) add(u utterance, text string) {
	want, got := normalize(u.reference), normalize(text)
	s.chars += len([]rune(want))
	s.errors += distance([]rune(want), []rune(got))
	s.total++
	if want == got {
		s.exact++
	}
	for _, term := range u.terms {
		s.terms++
		if containsTerm(got, normalize(term)) {
			s.hits++
		}
	}
}

func TestScore(t *testing.T) {
	if containsTerm("使用google和mysql", "go") || containsTerm("使用google和mysql", "sql") {
		t.Fatal("matched part of another word")
	}
	u := utterance{"test", "Go 的负载", []string{"Go", "负载"}}
	var s score
	s.add(u, "G O的负债。")
	s.add(u, "go的负载！")
	s.add(u, "")
	if want := (score{errors: 6, chars: 15, hits: 3, terms: 6, exact: 1, total: 3}); s != want {
		t.Fatalf("score %+v, want %+v", s, want)
	}
	if distance([]rune("如何排查"), []rune("如何去查查")) != 2 {
		t.Fatal("incorrect insertion/substitution cost")
	}
	for _, u := range corpus {
		for _, term := range u.terms {
			if !containsTerm(normalize(u.reference), normalize(term)) {
				t.Fatalf("missing term %q in %s", term, u.clip)
			}
		}
	}
}
