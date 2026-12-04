/*
 * TencentBlueKing is pleased to support the open source community by making 蓝鲸智云-DB管理系统(BlueKing-BK-DBM) available.
 * Copyright (C) 2017-2023 THL A29 Limited, a Tencent company. All rights reserved.
 * Licensed under the MIT License (the "License"); you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at https://opensource.org/licenses/MIT
 * Unless required by applicable law or agreed to in writing, software distributed under the License is distributed on
 * an "AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied. See the License for the
 * specific language governing permissions and limitations under the License.
 */

package rewrite

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
)

// Stitch 把每条 CREATE TABLE 的原文块替换为 tmysqlparse 生成的改写块。
// 除建表语句块以外的所有字节保持原样。改写块按建表顺序编号，不是 query_id。
func Stitch(src []byte, lines []parsedLine, blockDir, blockBase string) ([]byte, []TableInfo, error) {
	creates := make([]parsedLine, 0)
	for _, p := range lines {
		if p.Command == createTableCommand {
			creates = append(creates, p)
		}
	}

	var buf bytes.Buffer
	tables := make([]TableInfo, 0, len(creates))
	cursor := 0
	for i, p := range creates {
		orig := []byte(p.QueryString)
		rel := bytes.Index(src[cursor:], orig)
		if rel < 0 {
			return nil, nil, fmt.Errorf(
				"query_string not found verbatim: table=%s line=%d (check --print-query-length)", p.TableName, p.Line)
		}
		idx := cursor + rel

		blockPath := filepath.Join(blockDir, fmt.Sprintf("%s_%d.sql", blockBase, i+1))
		rewritten, err := os.ReadFile(blockPath)
		if err != nil {
			return nil, nil, fmt.Errorf(
				"read rewrite block %s failed (blocks fewer than CREATE TABLE statements, check source syntax): %w",
				blockPath, err)
		}
		// tmysqlparse 的改写块不带分号，也不带尾换行；补回分号才是完整语句。
		block := append(bytes.TrimRight(rewritten, "\r\n"), ';')

		buf.Write(src[cursor:idx])
		buf.Write(block)
		cursor = idx + len(orig)
		tables = append(tables, TableInfo{
			TableName: p.TableName,
			Line:      p.Line,
			ShardKey:  p.ShardKey,
			Changed:   !bytes.Equal(orig, block),
		})
	}
	buf.Write(src[cursor:])
	return buf.Bytes(), tables, nil
}
