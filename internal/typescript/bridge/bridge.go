// Package tsc gives pejla the parts it needs of Microsoft's TypeScript compiler. README.md says why it is a module of its own.
package tsc

import (
	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/diagnostics"
	"github.com/microsoft/TypeScript/tsc/internal/parser"
	"github.com/microsoft/TypeScript/tsc/internal/scanner"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
)

type (
	Diagnostic             = ast.Diagnostic
	Kind                   = ast.Kind
	Node                   = ast.Node
	SourceFile             = ast.SourceFile
	SourceFileParseOptions = ast.SourceFileParseOptions
	Scanner                = scanner.Scanner
	RootedFilePath         = tspath.RootedFilePath
	Message                = diagnostics.Message
)

const (
	KindArrayLiteralExpression        = ast.KindArrayLiteralExpression
	KindAsExpression                  = ast.KindAsExpression
	KindBinaryExpression              = ast.KindBinaryExpression
	KindBindingElement                = ast.KindBindingElement
	KindCallExpression                = ast.KindCallExpression
	KindCaseClause                    = ast.KindCaseClause
	KindCatchClause                   = ast.KindCatchClause
	KindClassExpression               = ast.KindClassExpression
	KindComputedPropertyName          = ast.KindComputedPropertyName
	KindConditionalExpression         = ast.KindConditionalExpression
	KindDoStatement                   = ast.KindDoStatement
	KindElementAccessExpression       = ast.KindElementAccessExpression
	KindEndOfFile                     = ast.KindEndOfFile
	KindEqualsToken                   = ast.KindEqualsToken
	KindForInStatement                = ast.KindForInStatement
	KindForOfStatement                = ast.KindForOfStatement
	KindForStatement                  = ast.KindForStatement
	KindIdentifier                    = ast.KindIdentifier
	KindIfStatement                   = ast.KindIfStatement
	KindJsxElement                    = ast.KindJsxElement
	KindJsxExpression                 = ast.KindJsxExpression
	KindJsxFragment                   = ast.KindJsxFragment
	KindJsxSelfClosingElement         = ast.KindJsxSelfClosingElement
	KindJsxText                       = ast.KindJsxText
	KindLastToken                     = ast.KindLastToken
	KindNoSubstitutionTemplateLiteral = ast.KindNoSubstitutionTemplateLiteral
	KindNumericLiteral                = ast.KindNumericLiteral
	KindObjectLiteralExpression       = ast.KindObjectLiteralExpression
	KindParameter                     = ast.KindParameter
	KindParenthesizedExpression       = ast.KindParenthesizedExpression
	KindPrivateIdentifier             = ast.KindPrivateIdentifier
	KindPropertyAccessExpression      = ast.KindPropertyAccessExpression
	KindPropertyAssignment            = ast.KindPropertyAssignment
	KindPropertyDeclaration           = ast.KindPropertyDeclaration
	KindSatisfiesExpression           = ast.KindSatisfiesExpression
	KindShorthandPropertyAssignment   = ast.KindShorthandPropertyAssignment
	KindStringLiteral                 = ast.KindStringLiteral
	KindSwitchStatement               = ast.KindSwitchStatement
	KindTemplateExpression            = ast.KindTemplateExpression
	KindTemplateLiteralType           = ast.KindTemplateLiteralType
	KindTryStatement                  = ast.KindTryStatement
	KindVariableDeclaration           = ast.KindVariableDeclaration
	KindVariableDeclarationList       = ast.KindVariableDeclarationList
	KindWhileStatement                = ast.KindWhileStatement
	KindWithStatement                 = ast.KindWithStatement
	ModifierFlagsOverride             = ast.ModifierFlagsOverride
	ScriptKindTS                      = core.ScriptKindTS
	ScriptKindTSX                     = core.ScriptKindTSX
)

var (
	HasSyntacticModifier                    = ast.HasSyntacticModifier
	IsAssignmentTarget                      = ast.IsAssignmentTarget
	IsBinaryExpression                      = ast.IsBinaryExpression
	IsBlock                                 = ast.IsBlock
	IsCallExpression                        = ast.IsCallExpression
	IsClassLike                             = ast.IsClassLike
	IsClassStaticBlockDeclaration           = ast.IsClassStaticBlockDeclaration
	IsConstructorDeclaration                = ast.IsConstructorDeclaration
	IsFunctionLikeDeclaration               = ast.IsFunctionLikeDeclaration
	IsIdentifier                            = ast.IsIdentifier
	IsLogicalBinaryOperator                 = ast.IsLogicalBinaryOperator
	IsLogicalOrCoalescingAssignmentOperator = ast.IsLogicalOrCoalescingAssignmentOperator
	IsLogicalOrCoalescingBinaryOperator     = ast.IsLogicalOrCoalescingBinaryOperator
	IsModuleDeclaration                     = ast.IsModuleDeclaration
	IsObjectLiteralExpression               = ast.IsObjectLiteralExpression
	IsParenthesizedExpression               = ast.IsParenthesizedExpression
	IsPropertyAccessExpression              = ast.IsPropertyAccessExpression
	IsPropertyDeclaration                   = ast.IsPropertyDeclaration
	IsThisParameter                         = ast.IsThisParameter
	Version                                 = core.Version
	ParseSourceFile                         = parser.ParseSourceFile
	NewScanner                              = scanner.NewScanner
	SkipTrivia                              = scanner.SkipTrivia
	Asterisk_Slash_expected                 = diagnostics.Asterisk_Slash_expected
	Unterminated_regular_expression_literal = diagnostics.Unterminated_regular_expression_literal
	Unterminated_string_literal             = diagnostics.Unterminated_string_literal
	Unterminated_template_literal           = diagnostics.Unterminated_template_literal
)
