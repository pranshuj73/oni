package providers

import (
	"reflect"
	"testing"
)

func TestSelectHLSVariant(t *testing.T) {
	master := "#EXTM3U\n" +
		"#EXT-X-STREAM-INF:BANDWIDTH=1,RESOLUTION=1920x1080\nhi/index.m3u8\n" +
		"#EXT-X-STREAM-INF:BANDWIDTH=1,RESOLUTION=1280x720\nhttps://cdn.example/720.m3u8\n"
	base := "https://host.example/m/abc/master.m3u8?t=1"

	cases := map[string]string{
		"1080": "https://host.example/m/abc/hi/index.m3u8",
		"720p": "https://cdn.example/720.m3u8",
		"480":  base,
		"best": base,
	}
	for q, want := range cases {
		if got := selectHLSVariant(master, base, q); got != want {
			t.Errorf("quality %q: got %q, want %q", q, got, want)
		}
	}
}

func TestMiruroEnglishSubs(t *testing.T) {
	p := NewMiruroProvider()

	inline := `{provider:"sun",servers:[],subtitles:[{language:"fr",label:"French",file:"https://x/fr.vtt",format:"vtt",default:true},` +
		`{language:"en",label:"English (2)",file:"https://x/en2.vtt",format:"vtt",default:false},` +
		`{language:"en",label:"English",file:"https://x/en.vtt",format:"vtt",default:true}]}`
	if got, want := p.englishSubs(inline, ""), []string{"https://x/en.vtt", "https://x/en2.vtt"}; !reflect.DeepEqual(got, want) {
		t.Errorf("inline: got %v, want %v", got, want)
	}

	hoisted := `ac[0]={language:"en",label:"Wrong var",file:"https://x/no.vtt",format:"vtt",default:true};` +
		`c[0]={language:"es",label:"Spanish",file:"https://x/es.vtt",format:"vtt",default:false};` +
		`c[1]={language:"en",label:"English",file:"https://x/yes.vtt",format:"vtt",default:true};`
	prov := `{provider:"bee",servers:[],subtitles:c,}`
	if got, want := p.englishSubs(prov, hoisted), []string{"https://x/yes.vtt"}; !reflect.DeepEqual(got, want) {
		t.Errorf("hoisted: got %v, want %v", got, want)
	}
}
