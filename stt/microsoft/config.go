package microsoft

import "encoding/json"

func ConfigFromJson(id int, data []byte) Config {
	var c Config
	json.Unmarshal(data, &c)
	c.ID = id
	return c
}
