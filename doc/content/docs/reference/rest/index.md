---
title: REST API
description: HTTP API reference
weight: 80
---
<!-- Generated content, do not edit! -->


HTTP API reference

## Table of Contents

HTTP Request | Description
-------------|------------
PUT [/config](#putconfig) | Change configuration settings at runtime.
GET [/domains](#getdomains) | Get the list of correlation domains.
GET [/domain/{domain}/classes](#getdomaindomainclasses) | Get the list of classes for a domain.
POST [/graphs/goals](#postgraphsgoals) | Create a correlation graph from start objects to goal queries.
POST [/graphs/neighbors](#postgraphsneighbors) | Create a neighborhood graph around a start object to a given depth.
POST [/graphs/neighbours](#postgraphsneighbours) | Create a neighborhood graph around a start object to a given depth.
POST [/lists/goals](#postlistsgoals) | Create a list of goal nodes related to a starting point.
GET [/objects](#getobjects) | Execute a query, returns a list of JSON objects.
GET [/help](#gethelp) | Get help about all domains.
GET [/help/{domain}](#gethelpdomain) | Get help about a specific domain.
GET [/console](#getconsole) | Get current console state.
PUT [/console](#putconsole) | Make console state available to an agent.
PUT [/console/events](#putconsoleevents) | Send a display update to the console.
GET [/console/events](#getconsoleevents) | SSE event stream of console display updates from an agent.

## configure

### PUT /config {#putconfig}

Modify selected configuration settings (e.g. log verbosity) on a running service.


#### Query Parameters

- `verbose` *(integer)* Verbose level for logging.

### Responses

#### 200 Response

OK

```json
{}
```

#### Field Definitions

## console

### GET /console {#getconsole}

Returns the current console state set by a browser client via PUT /console. Enables agents to discover what the user is looking at.


### Responses

#### 200 Response

OK

```json
{
   "search": {
      "goals": {
         "goals": [
            "k8s:Pod",
            "metric:metric"
         ],
         "start": {
            "class": {},
            "constraint": {
               "end": "2017-07-21T17:32:28.1341231Z",
               "limit": 46,
               "queryLimit": 83,
               "start": "2017-07-21T17:32:28.1341231Z",
               "totalLimit": 46,
               "totalQueryLimit": 85
            },
            "objects": [],
            "queries": [
               "k8s:Pod:{\"namespace\":\"default\",\"name\":\"my-pod\"}"
            ]
         }
      },
      "neighbors": {
         "depth": 33,
         "start": {
            "class": {},
            "constraint": {
               "end": "2017-07-21T17:32:28.1341231Z",
               "limit": 18,
               "queryLimit": 47,
               "start": "2017-07-21T17:32:28.1341231Z",
               "totalLimit": 95,
               "totalQueryLimit": 95
            },
            "objects": [],
            "queries": [
               "k8s:Pod:{\"namespace\":\"default\",\"name\":\"my-pod\"}"
            ]
         }
      }
   },
   "view": {}
}
```

#### Field Definitions

- `view` The main console view displays the results of this query.
- `search` The troubleshooting panel displays the results of this correlation search.

#### 404 Response

no console state available

```json
{
   "error": "An error occurred"
}
```

### PUT /console {#putconsole}

Store console state so an agent can read it via MCP tool get_console. The MCP client must have the same session (Authorization header) as the REST client.


### Request

```json
{
   "search": {
      "goals": {
         "goals": [
            "k8s:Pod",
            "metric:metric"
         ],
         "start": {
            "class": {},
            "constraint": {
               "end": "2017-07-21T17:32:28.1341231Z",
               "limit": 46,
               "queryLimit": 83,
               "start": "2017-07-21T17:32:28.1341231Z",
               "totalLimit": 46,
               "totalQueryLimit": 85
            },
            "objects": [],
            "queries": [
               "k8s:Pod:{\"namespace\":\"default\",\"name\":\"my-pod\"}"
            ]
         }
      },
      "neighbors": {
         "depth": 33,
         "start": {
            "class": {},
            "constraint": {
               "end": "2017-07-21T17:32:28.1341231Z",
               "limit": 18,
               "queryLimit": 47,
               "start": "2017-07-21T17:32:28.1341231Z",
               "totalLimit": 95,
               "totalQueryLimit": 95
            },
            "objects": [],
            "queries": [
               "k8s:Pod:{\"namespace\":\"default\",\"name\":\"my-pod\"}"
            ]
         }
      }
   },
   "view": {}
}
```

#### Field Definitions

- `view` The main console view displays the results of this query.
- `search` The troubleshooting panel displays the results of this correlation search.

### Responses

#### 200 Response

Console display updated successfully

```json
{}
```

#### Field Definitions

#### 400 Response

invalid parameters

```json
{
   "error": "An error occurred"
}
```

### PUT /console/events {#putconsoleevents}

Push a console display update to the SSE event stream. The update is delivered to the browser client connected via GET /console/events. Enables agents to direct the console to display specific data.


### Request

```json
{
   "search": {
      "goals": {
         "goals": [
            "k8s:Pod",
            "metric:metric"
         ],
         "start": {
            "class": {},
            "constraint": {
               "end": "2017-07-21T17:32:28.1341231Z",
               "limit": 46,
               "queryLimit": 83,
               "start": "2017-07-21T17:32:28.1341231Z",
               "totalLimit": 46,
               "totalQueryLimit": 85
            },
            "objects": [],
            "queries": [
               "k8s:Pod:{\"namespace\":\"default\",\"name\":\"my-pod\"}"
            ]
         }
      },
      "neighbors": {
         "depth": 33,
         "start": {
            "class": {},
            "constraint": {
               "end": "2017-07-21T17:32:28.1341231Z",
               "limit": 18,
               "queryLimit": 47,
               "start": "2017-07-21T17:32:28.1341231Z",
               "totalLimit": 95,
               "totalQueryLimit": 95
            },
            "objects": [],
            "queries": [
               "k8s:Pod:{\"namespace\":\"default\",\"name\":\"my-pod\"}"
            ]
         }
      }
   },
   "view": {}
}
```

#### Field Definitions

- `view` The main console view displays the results of this query.
- `search` The troubleshooting panel displays the results of this correlation search.

### Responses

#### 200 Response

Update sent successfully

```json
{}
```

#### Field Definitions

#### 400 Response

invalid parameters

```json
{
   "error": "An error occurred"
}
```

#### 404 Response

no console connected

```json
{
   "error": "An error occurred"
}
```

### GET /console/events {#getconsoleevents}

Updates are triggered by update requests from MCP tool show_in_console. The MCP client must have the same session (Authorization header) as the REST client.


### Responses

#### 200 Response

SSE stream where each event's data field contains a JSON-encoded Console object.


## correlate

### POST /graphs/goals {#postgraphsgoals}

Specify a set of start objects, as queries or serialized objects, and a goal class. Returns a graph containing all paths leading from a start object to a goal object.


#### Query Parameters

- `options` *(object)* Options controlling the form of the returned graph.

### Request

```json
{
   "goals": [
      "k8s:Pod",
      "metric:metric"
   ],
   "start": {
      "class": {},
      "constraint": {
         "end": "2017-07-21T17:32:28.1341231Z",
         "limit": 5,
         "queryLimit": 2,
         "start": "2017-07-21T17:32:28.1341231Z",
         "totalLimit": 85,
         "totalQueryLimit": 4
      },
      "objects": [
         {}
      ],
      "queries": [
         "k8s:Pod:{\"namespace\":\"default\",\"name\":\"my-pod\"}"
      ]
   }
}
```

#### Field Definitions

- `goals` *(array of Class, required)* Goal classes in DOMAIN:CLASS format, e.g. log:application, alert:alert

- `start` Starting point for the search.

### Responses

#### 200 Response

OK

```json
{
   "edges": [
      {
         "goal": {},
         "rules": [
            {
               "name": "kwHUMGhWzG",
               "queries": []
            }
         ],
         "start": {}
      }
   ],
   "nodes": [
      {
         "class": "pld7aFPfYJ",
         "count": 11,
         "queries": [
            {
               "count": 23,
               "query": {},
               "statuses": []
            }
         ],
         "result": [
            {}
         ]
      }
   ],
   "truncation": {
      "condition": "6q1Xh3S7gY",
      "limit": 59
   }
}
```

#### Field Definitions

- `truncation` Present when traversal stopped after reaching a configured total limit.
- `edges` *(array of Edge)* List of graph edges.
- `nodes` *(array of Node)* List of graph nodes.

**Edge**
- `start`: Class name of the start node.
- `goal`: Class name of the goal node.
- `rules` *(array of Rule)*: Set of rules followed along this edge.

**Rule**
- `name` *(string, required)*: Name is an optional descriptive name.
- `queries` *(array of QueryCount)*: Queries generated while following this rule.

**QueryCount**
- `count` *(integer)*: Number of results, omitted if the query was not executed.
- `query`: Query for correlation data.
- `statuses` *(array of StatusCount)*: Statuses found on data objects for this query.

**StatusCount**
- `status` *(string, required)*: Status for correlation data.
- `count` *(integer)*: Number of instances found, omitted if none.

**Node**
- `class` *(string, required)*: Full class name.
- `queries` *(array of QueryCount)*: Queries yielding results for this class.
- `count` *(integer)*: Number of results for this class, after de-duplication.
- `result` *(array of Object)*: Serialized result contents, may be large.

**QueryCount**
- `count` *(integer)*: Number of results, omitted if the query was not executed.
- `query`: Query for correlation data.
- `statuses` *(array of StatusCount)*: Statuses found on data objects for this query.

**StatusCount**
- `status` *(string, required)*: Status for correlation data.
- `count` *(integer)*: Number of instances found, omitted if none.

#### 400 Response

invalid parameters

```json
{
   "error": "An error occurred"
}
```

#### 404 Response

result not found

```json
{
   "error": "An error occurred"
}
```

### POST /graphs/neighbors {#postgraphsneighbors}

Specify a set of start objects, as queries or serialized objects, and a depth for the neighborhood search. Returns a graph of all paths with depth or less edges leading from start objects.


#### Query Parameters

- `options` *(object)* Options controlling the form of the returned graph.

### Request

```json
{
   "depth": 49,
   "start": {
      "class": {},
      "constraint": {
         "end": "2017-07-21T17:32:28.1341231Z",
         "limit": 84,
         "queryLimit": 52,
         "start": "2017-07-21T17:32:28.1341231Z",
         "totalLimit": 46,
         "totalQueryLimit": 55
      },
      "objects": [
         {}
      ],
      "queries": [
         "k8s:Pod:{\"namespace\":\"default\",\"name\":\"my-pod\"}"
      ]
   }
}
```

#### Field Definitions

- `depth` *(integer, required)* Maximum number of correlation steps to follow from the start. Depth 1 returns direct correlations only.

- `start` Starting point for the search.

### Responses

#### 200 Response

OK

```json
{
   "edges": [
      {
         "goal": {},
         "rules": [
            {
               "name": "kwHUMGhWzG",
               "queries": []
            }
         ],
         "start": {}
      }
   ],
   "nodes": [
      {
         "class": "pld7aFPfYJ",
         "count": 11,
         "queries": [
            {
               "count": 23,
               "query": {},
               "statuses": []
            }
         ],
         "result": [
            {}
         ]
      }
   ],
   "truncation": {
      "condition": "6q1Xh3S7gY",
      "limit": 59
   }
}
```

#### Field Definitions

- `truncation` Present when traversal stopped after reaching a configured total limit.
- `edges` *(array of Edge)* List of graph edges.
- `nodes` *(array of Node)* List of graph nodes.

**Edge**
- `start`: Class name of the start node.
- `goal`: Class name of the goal node.
- `rules` *(array of Rule)*: Set of rules followed along this edge.

**Rule**
- `name` *(string, required)*: Name is an optional descriptive name.
- `queries` *(array of QueryCount)*: Queries generated while following this rule.

**QueryCount**
- `count` *(integer)*: Number of results, omitted if the query was not executed.
- `query`: Query for correlation data.
- `statuses` *(array of StatusCount)*: Statuses found on data objects for this query.

**StatusCount**
- `status` *(string, required)*: Status for correlation data.
- `count` *(integer)*: Number of instances found, omitted if none.

**Node**
- `class` *(string, required)*: Full class name.
- `queries` *(array of QueryCount)*: Queries yielding results for this class.
- `count` *(integer)*: Number of results for this class, after de-duplication.
- `result` *(array of Object)*: Serialized result contents, may be large.

**QueryCount**
- `count` *(integer)*: Number of results, omitted if the query was not executed.
- `query`: Query for correlation data.
- `statuses` *(array of StatusCount)*: Statuses found on data objects for this query.

**StatusCount**
- `status` *(string, required)*: Status for correlation data.
- `count` *(integer)*: Number of instances found, omitted if none.

#### 400 Response

invalid parameters

```json
{
   "error": "An error occurred"
}
```

#### 404 Response

result not found

```json
{
   "error": "An error occurred"
}
```

### POST /graphs/neighbours {#postgraphsneighbours}

Specify a set of start objects, as queries or serialized objects, and a depth for the neighborhood search. Returns a graph of all paths with depth or less edges leading from start objects.


#### Query Parameters

- `options` *(object)* Options controlling the form of the returned graph.

### Request

```json
{
   "depth": 49,
   "start": {
      "class": {},
      "constraint": {
         "end": "2017-07-21T17:32:28.1341231Z",
         "limit": 84,
         "queryLimit": 52,
         "start": "2017-07-21T17:32:28.1341231Z",
         "totalLimit": 46,
         "totalQueryLimit": 55
      },
      "objects": [
         {}
      ],
      "queries": [
         "k8s:Pod:{\"namespace\":\"default\",\"name\":\"my-pod\"}"
      ]
   }
}
```

#### Field Definitions

- `depth` *(integer, required)* Maximum number of correlation steps to follow from the start. Depth 1 returns direct correlations only.

- `start` Starting point for the search.

### Responses

#### 200 Response

OK

```json
{
   "edges": [
      {
         "goal": {},
         "rules": [
            {
               "name": "kwHUMGhWzG",
               "queries": []
            }
         ],
         "start": {}
      }
   ],
   "nodes": [
      {
         "class": "pld7aFPfYJ",
         "count": 11,
         "queries": [
            {
               "count": 23,
               "query": {},
               "statuses": []
            }
         ],
         "result": [
            {}
         ]
      }
   ],
   "truncation": {
      "condition": "6q1Xh3S7gY",
      "limit": 59
   }
}
```

#### Field Definitions

- `truncation` Present when traversal stopped after reaching a configured total limit.
- `edges` *(array of Edge)* List of graph edges.
- `nodes` *(array of Node)* List of graph nodes.

**Edge**
- `start`: Class name of the start node.
- `goal`: Class name of the goal node.
- `rules` *(array of Rule)*: Set of rules followed along this edge.

**Rule**
- `name` *(string, required)*: Name is an optional descriptive name.
- `queries` *(array of QueryCount)*: Queries generated while following this rule.

**QueryCount**
- `count` *(integer)*: Number of results, omitted if the query was not executed.
- `query`: Query for correlation data.
- `statuses` *(array of StatusCount)*: Statuses found on data objects for this query.

**StatusCount**
- `status` *(string, required)*: Status for correlation data.
- `count` *(integer)*: Number of instances found, omitted if none.

**Node**
- `class` *(string, required)*: Full class name.
- `queries` *(array of QueryCount)*: Queries yielding results for this class.
- `count` *(integer)*: Number of results for this class, after de-duplication.
- `result` *(array of Object)*: Serialized result contents, may be large.

**QueryCount**
- `count` *(integer)*: Number of results, omitted if the query was not executed.
- `query`: Query for correlation data.
- `statuses` *(array of StatusCount)*: Statuses found on data objects for this query.

**StatusCount**
- `status` *(string, required)*: Status for correlation data.
- `count` *(integer)*: Number of instances found, omitted if none.

#### 400 Response

invalid parameters

```json
{
   "error": "An error occurred"
}
```

#### 404 Response

result not found

```json
{
   "error": "An error occurred"
}
```

### POST /lists/goals {#postlistsgoals}

Specify a set of start objects, as queries or serialized objects, and a goal class. Returns a list of all objects of the goal class that can be reached from a start object.


### Request

```json
{
   "goals": [
      "k8s:Pod",
      "metric:metric"
   ],
   "start": {
      "class": {},
      "constraint": {
         "end": "2017-07-21T17:32:28.1341231Z",
         "limit": 5,
         "queryLimit": 2,
         "start": "2017-07-21T17:32:28.1341231Z",
         "totalLimit": 85,
         "totalQueryLimit": 4
      },
      "objects": [
         {}
      ],
      "queries": [
         "k8s:Pod:{\"namespace\":\"default\",\"name\":\"my-pod\"}"
      ]
   }
}
```

#### Field Definitions

- `goals` *(array of Class, required)* Goal classes in DOMAIN:CLASS format, e.g. log:application, alert:alert

- `start` Starting point for the search.

### Responses

#### 200 Response

OK

```json
[
   {
      "class": "zeoT0L8r30",
      "count": 88,
      "queries": [
         {
            "count": 24,
            "query": {},
            "statuses": []
         }
      ],
      "result": [
         {}
      ]
   }
]
```

#### Field Definitions

#### 400 Response

invalid parameters

```json
{
   "error": "An error occurred"
}
```

#### 404 Response

result not found

```json
{
   "error": "An error occurred"
}
```

## query

### GET /domains {#getdomains}

Returns a list of Korrel8r domains and the stores configured for each domain.


### Responses

#### 200 Response

OK

```json
[
   {
      "description": "mNkB33ionw",
      "name": "u9MxNmGyAV",
      "stores": [
         {}
      ]
   }
]
```

#### Field Definitions

#### 400 Response

invalid parameters

```json
{
   "error": "An error occurred"
}
```

#### 404 Response

result not found

```json
{
   "error": "An error occurred"
}
```

### GET /domain/{domain}/classes {#getdomaindomainclasses}

Returns a list of class names for the specified domain.


#### Path Parameters

- `domain` *(string, required)* Name of the domain to list classes for

### Responses

#### 200 Response

OK

```json
[
   "Pod",
   "Service",
   "Deployment"
]
```

#### Field Definitions

#### 400 Response

invalid parameters

```json
{
   "error": "An error occurred"
}
```

#### 404 Response

domain not found

```json
{
   "error": "An error occurred"
}
```

### GET /objects {#getobjects}

Execute a single Korrel8r 'query' and return the list of serialized objects found. Does not perform any correlation actions.


#### Query Parameters

- `query` *(string, required)* Query string.

- `constraint` *(object)* Constrains the objects that will be included in results.

### Responses

#### 200 Response

OK

```json
[
   {}
]
```

#### Field Definitions

#### 400 Response

invalid parameters

```json
{
   "error": "An error occurred"
}
```

#### 404 Response

result not found

```json
{
   "error": "An error occurred"
}
```

### GET /help {#gethelp}

Returns full documentation for all correlation domains, including class names, query syntax, and examples.


### Responses

#### 200 Response

OK

```json
{
   "documentation": "0iOtQNQsLi"
}
```

#### Field Definitions

- `documentation` *(string, required)* Full documentation text for one or more domains.

### GET /help/{domain} {#gethelpdomain}

Returns full documentation for a single domain, including class names, query syntax, and examples.


#### Path Parameters

- `domain` *(string, required)* Name of the domain to get help for

### Responses

#### 200 Response

OK

```json
{
   "documentation": "0iOtQNQsLi"
}
```

#### Field Definitions

- `documentation` *(string, required)* Full documentation text for one or more domains.

#### 404 Response

domain not found

```json
{
   "error": "An error occurred"
}
```

